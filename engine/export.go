package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	_ "github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/df-mc/dragonfly/server/world/mcdb"
	"github.com/df-mc/dragonfly/server/world/mcdb/leveldat"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// exportWorld writes blocks as a Bedrock world that phones and PCs can open directly: flat, creative, cheats on.
// piece gives the blocks and details of one part of the ground, so big maps are written a part at a time.
func exportWorld(piece func(Box) (*Volume, []handJob, error), b Box, name string, ground int32, spawn [3]int32, work, file string) error {
	world.DefaultBlockRegistry.Finalize()
	reg := world.DefaultBlockRegistry
	air, _ := reg.StateToRuntimeID("minecraft:air", nil)
	named := func(n string) uint32 { id, _ := stateRID(State{Name: n}); return id }
	bed, dirt, grass, water := named("minecraft:bedrock"), named("minecraft:dirt"), named("minecraft:grass_block"), named("minecraft:water")
	_ = os.RemoveAll(work)
	db, err := mcdb.Config{Blocks: reg}.Open(work)
	if err != nil {
		return err
	}
	fail := func(err error) error { _ = db.Close(); return err }
	for tx := (b.X1>>4 - 2) >> 3; tx <= (b.X2>>4+2)>>3; tx++ {
		for tz := (b.Z1>>4 - 2) >> 3; tz <= (b.Z2>>4+2)>>3; tz++ {
			v, extra, rids := (*Volume)(nil), map[[3]int32]handJob{}, []uint32(nil)
			if c := (Box{max(b.X1, tx<<7), max(b.Z1, tz<<7), min(b.X2, tx<<7+127), min(b.Z2, tz<<7+127), b.Top}); c.X1 <= c.X2 && c.Z1 <= c.Z2 {
				var l []handJob
				if v, l, err = piece(Box{max(b.X1, c.X1-1), max(b.Z1, c.Z1-1), min(b.X2, c.X2+1), min(b.Z2, c.Z2+1), c.Top}); err != nil { // one more all round, for beds that lie across the join
					return fail(err)
				}
				for _, j := range l {
					extra[[3]int32{j.X, j.Y, j.Z}] = j
				}
				rids = make([]uint32, len(v.States))
				for i, s := range v.States {
					rids[i] = air
					if i > 0 && s.Name != digName {
						if id, ok := stateRID(s); ok {
							rids[i] = id
						}
					}
				}
			}
			for cx := max(tx<<3, b.X1>>4-2); cx <= min(tx<<3+7, b.X2>>4+2); cx++ {
				for cz := max(tz<<3, b.Z1>>4-2); cz <= min(tz<<3+7, b.Z2>>4+2); cz++ {
					c := chunk.New(reg, world.Overworld.Range())
					for x := uint8(0); x < 16; x++ {
						for z := uint8(0); z < 16; z++ {
							if X, Z := cx<<4|int32(x), cz<<4|int32(z); v == nil || X < b.X1 || X > b.X2 || Z < b.Z1 || Z > b.Z2 {
								c.SetBlock(x, int16(ground-3), z, 0, bed)
								c.SetBlock(x, int16(ground-2), z, 0, dirt)
								c.SetBlock(x, int16(ground-1), z, 0, dirt)
								c.SetBlock(x, int16(ground), z, 0, grass)
							}
							for y := -64; y < 320; y++ {
								c.SetBiome(x, int16(y), z, 1)
							}
						}
					}
					col := &chunk.Column{Chunk: c}
					for sy := int32(-4); v != nil && sy < 20; sy++ {
						s := v.Sections[[3]int32{cx, sy, cz}]
						if s == nil {
							continue
						}
						for i, b := range s.B {
							if b == 0 {
								continue
							}
							p := [3]int32{cx<<4 | int32(i&15), sy<<4 | int32(i>>8), cz<<4 | int32(i>>4&15)}
							c.SetBlock(uint8(i&15), int16(p[1]), uint8(i>>4&15), 0, rids[b])
							if _, wet := s.Water[uint16(i)]; wet {
								c.SetBlock(uint8(i&15), int16(p[1]), uint8(i>>4&15), 1, water)
							}
							var d map[string]any
							if j, ok := extra[p]; ok {
								d = j.record()
							} else {
								d = blockRecord(strings.TrimPrefix(v.States[b].Name, "minecraft:"))
								if q := propsOf(v.States[b].Props); q["head_piece_bit"] == "true" { // the pillow end takes its colour from the foot
									f := [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}[atoi(q["direction"])&3]
									if j, ok := extra[[3]int32{p[0] - f[0], p[1], p[2] - f[1]}]; ok {
										d = map[string]any{"id": "Bed", "color": j.Color}
									}
								}
							}
							if d != nil {
								d["isMovable"] = uint8(1)
								col.BlockEntities = append(col.BlockEntities, chunk.BlockEntity{Pos: cube.Pos{int(p[0]), int(p[1]), int(p[2])}, Data: d})
							}
						}
					}
					if err := db.StoreColumn(world.ChunkPos{cx, cz}, world.Overworld, col); err != nil {
						return fail(err)
					}
				}
			}
		}
	}
	if err := db.Close(); err != nil {
		return err
	}
	if err := flatLevel(filepath.Join(work, "level.dat"), name, spawn); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(work, "levelname.txt"), []byte(name), 0o644); err != nil {
		return err
	}
	out, err := os.Create(file)
	if err != nil {
		return err
	}
	z := zip.NewWriter(out)
	err = filepath.Walk(work, func(p string, i os.FileInfo, err error) error {
		if err != nil || i.IsDir() || i.Name() == "LOCK" || strings.HasSuffix(i.Name(), ".log") && strings.HasPrefix(i.Name(), "LOG") || i.Name() == "level.dat_old" {
			return err
		}
		rel, _ := filepath.Rel(work, p)
		w, err := z.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	})
	if e := z.Close(); err == nil {
		err = e
	}
	if e := out.Close(); err == nil {
		err = e
	}
	_ = os.RemoveAll(work)
	return err
}

func flatLevel(file, name string, spawn [3]int32) error {
	dat, err := leveldat.ReadFile(file)
	if err != nil {
		return err
	}
	var d leveldat.Data
	if err := dat.Unmarshal(&d); err != nil {
		return err
	}
	// The same settings as the Red Barn Farm file, which is known to open.
	d.LevelName = name
	d.FlatWorldLayers = `{"biome_id":1,"block_layers":[{"block_name":"minecraft:bedrock","count":1},{"block_name":"minecraft:dirt","count":2},{"block_name":"minecraft:grass_block","count":1}],"encoding_version":6,"preset_id":"ClassicFlat","structure_options":null,"world_version":"version.post_1_18"}` + "\n"
	d.Generator, d.GameType, d.Difficulty = 2, 1, 0
	d.CheatsEnabled, d.CommandsEnabled = true, true
	d.SpawnX, d.SpawnY, d.SpawnZ, d.SpawnRadius = spawn[0], spawn[1], spawn[2], 0
	d.LimitedWorldOriginX, d.LimitedWorldOriginY, d.LimitedWorldOriginZ = d.SpawnX, d.SpawnY, d.SpawnZ
	d.Time, d.RainLevel, d.LightningLevel, d.RainTime, d.LightningTime = 1000, 0, 0, 100000, 100000
	d.ShowCoordinates = true
	d.LastOpenedWithVersion, d.MinimumCompatibleClientVersion = []int32{1, 26, 30, 0, 0}, []int32{1, 26, 30, 0, 0}
	d.InventoryVersion, d.NetworkVersion, d.StorageVersion = "1.26.30", 1001, 10
	if err := dat.Marshal(d); err != nil {
		return err
	}
	return dat.WriteFile(file)
}

// record turns a sign, chest, bed or pot into the form a saved world keeps it in.
func (j handJob) record() map[string]any {
	if len(j.Raw) > 0 { // it came from a Bedrock map, so it goes back exactly as it was
		var m map[string]any
		if nbt.UnmarshalEncoding(j.Raw, &m, nbt.LittleEndian) == nil {
			for _, k := range []string{"x", "y", "z", "pairx", "pairz", "pairlead"} {
				delete(m, k)
			}
			return m
		}
	}
	n := strings.TrimPrefix(j.Block.Name, "minecraft:")
	d := blockRecord(n)
	switch j.Kind {
	case "sign":
		side := func(t string) map[string]any {
			return map[string]any{"Text": t, "TextOwner": "", "SignTextColor": int32(-16777216), "IgnoreLighting": uint8(0), "HideGlowOutline": uint8(0), "PersistFormatting": uint8(1)}
		}
		d = map[string]any{"id": "Sign", "IsWaxed": uint8(0), "LockedForEditingBy": int64(-1), "FrontText": side(j.Text), "BackText": side(j.Back)}
		if strings.Contains(n, "hanging") {
			d["id"] = "HangingSign"
		}
	case "bed":
		d = map[string]any{"id": "Bed", "color": j.Color}
	case "pot":
		d = map[string]any{"id": "FlowerPot", "PlantBlock": map[string]any{"name": "minecraft:" + j.Plant, "states": map[string]any{}, "version": int32(1<<24 | 26<<16 | 30<<8)}}
	case "items":
		if d == nil {
			return nil
		}
		l := []map[string]any{}
		for _, q := range j.Items {
			l = append(l, map[string]any{"Name": "minecraft:" + q.Name, "Count": q.Count, "Damage": q.Data, "Slot": q.Slot, "WasPickedUp": uint8(0)})
		}
		d["Items"] = l
	}
	return d
}

// blockRecord is the extra record some blocks need to work or show up at all.
func blockRecord(n string) map[string]any {
	items := func(id string) map[string]any { return map[string]any{"id": id, "Items": []map[string]any{}} }
	if strings.HasSuffix(n, "shulker_box") {
		return items("ShulkerBox")
	}
	switch n {
	case "chest", "trapped_chest":
		return items("Chest")
	case "barrel":
		return items("Barrel")
	case "furnace", "lit_furnace":
		return items("Furnace")
	case "blast_furnace", "lit_blast_furnace":
		return items("BlastFurnace")
	case "smoker", "lit_smoker":
		return items("Smoker")
	case "dispenser":
		return items("Dispenser")
	case "dropper":
		return items("Dropper")
	case "hopper":
		return items("Hopper")
	case "cauldron":
		return map[string]any{"id": "Cauldron", "Items": []map[string]any{}, "PotionId": int16(-1), "PotionType": int16(-1)}
	case "bed":
		return map[string]any{"id": "Bed", "color": uint8(14)}
	case "enchanting_table":
		return map[string]any{"id": "EnchantTable", "rott": float32(0)}
	case "beacon":
		return map[string]any{"id": "Beacon", "primary": int32(0), "secondary": int32(0)}
	case "bell":
		return map[string]any{"id": "Bell", "Ringing": uint8(0), "Direction": int32(0), "Ticks": int32(0)}
	case "campfire", "soul_campfire":
		return map[string]any{"id": "Campfire"}
	case "flower_pot":
		return map[string]any{"id": "FlowerPot"}
	}
	return nil
}

var exportProp = regexp.MustCompile(`"([^"]+)"=("[^"]*"|[^,\]]+)`)

func stateRID(s State) (uint32, bool) {
	reg := world.DefaultBlockRegistry
	reg.Finalize()
	def, ok := reg.DefaultProperties(s.Name)
	if !ok {
		return 0, false
	}
	p := map[string]any{}
	for k, x := range def {
		p[k] = x
	}
	for _, m := range exportProp.FindAllStringSubmatch(s.Props, -1) {
		switch def[m[1]].(type) {
		case uint8:
			p[m[1]] = map[string]uint8{"true": 1}[m[2]]
		case bool:
			p[m[1]] = m[2] == "true"
		case int32:
			n, _ := strconv.Atoi(m[2])
			p[m[1]] = int32(n)
		case string:
			p[m[1]] = strings.Trim(m[2], `"`)
		}
	}
	return reg.StateToRuntimeID(s.Name, p)
}
