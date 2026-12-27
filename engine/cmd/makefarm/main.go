// makefarm writes the Red Barn Farm design as a Bedrock world folder.
// Usage: makefarm expected.json outdir
package main

import (
	"encoding/json"
	"fmt"
	"log"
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
)

const (
	ground  = -61 // the grass layer of a flat world
	sizeX   = 128
	sizeZ   = 112
	network = 1001 // protocol of 1.26.30
)

var prop = regexp.MustCompile(`"([^"]+)"=("[^"]*"|[^,\]]+)`)

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// rid finds the runtime id of a block written the way commands write it.
func rid(s string) uint32 {
	reg := world.DefaultBlockRegistry
	name, _, _ := strings.Cut(s, " ")
	name = "minecraft:" + name
	def, ok := reg.DefaultProperties(name)
	if !ok {
		log.Fatal("unknown block ", name)
	}
	p := map[string]any{}
	for k, v := range def {
		p[k] = v
	}
	for _, m := range prop.FindAllStringSubmatch(s, -1) {
		switch def[m[1]].(type) {
		case uint8:
			p[m[1]] = map[string]uint8{"true": 1, "false": 0}[m[2]]
		case bool:
			p[m[1]] = m[2] == "true"
		case int32:
			p[m[1]] = int32(must(strconv.Atoi(m[2])))
		case string:
			p[m[1]] = strings.Trim(m[2], `"`)
		default:
			log.Fatal(name, " has no state ", m[1])
		}
	}
	id, ok := reg.StateToRuntimeID(name, p)
	if !ok {
		log.Fatalf("unknown state %s %v", name, p)
	}
	return id
}

func main() {
	var in [][5]any
	if err := json.Unmarshal(must(os.ReadFile(os.Args[1])), &in); err != nil {
		log.Fatal(err)
	}
	dir := os.Args[2]
	world.DefaultBlockRegistry.Finalize()
	bedrock, dirt, grass := rid("bedrock"), rid("dirt"), rid("grass_block")
	cols := map[world.ChunkPos]*chunk.Column{}
	for cx := int32(0); cx < sizeX/16; cx++ {
		for cz := int32(0); cz < sizeZ/16; cz++ {
			c := chunk.New(world.DefaultBlockRegistry, world.Overworld.Range())
			for x := uint8(0); x < 16; x++ {
				for z := uint8(0); z < 16; z++ {
					c.SetBlock(x, ground-3, z, 0, bedrock)
					c.SetBlock(x, ground-2, z, 0, dirt)
					c.SetBlock(x, ground-1, z, 0, dirt)
					c.SetBlock(x, ground, z, 0, grass)
					for y := -64; y < 320; y++ {
						c.SetBiome(x, int16(y), z, 1) // plains, as in a flat world
					}
				}
			}
			cols[world.ChunkPos{cx, cz}] = &chunk.Column{Chunk: c}
		}
	}
	at := map[[3]int]string{}
	cache := map[string]uint32{}
	for _, b := range in {
		x, y, z, s := int(b[0].(float64)), int(b[1].(float64)), int(b[2].(float64)), b[3].(string)
		id, ok := cache[s]
		if !ok {
			id = rid(s)
			cache[s] = id
		}
		at[[3]int{x, y, z}] = s
		cols[world.ChunkPos{int32(x >> 4), int32(z >> 4)}].Chunk.SetBlock(uint8(x&15), int16(y+ground), uint8(z&15), 0, id)
	}
	// Containers need their own record, and chests side by side are joined into doubles.
	joined := map[[3]int]bool{}
	entities := 0
	add := func(p [3]int, d map[string]any) {
		d["isMovable"] = uint8(1)
		c := cols[world.ChunkPos{int32(p[0] >> 4), int32(p[2] >> 4)}]
		c.BlockEntities = append(c.BlockEntities, chunk.BlockEntity{Pos: cube.Pos{p[0], p[1] + ground, p[2]}, Data: d})
		entities++
	}
	for _, b := range in {
		p := [3]int{int(b[0].(float64)), int(b[1].(float64)), int(b[2].(float64))}
		s := b[3].(string)
		name, _, _ := strings.Cut(s, " ")
		if at[p] != s {
			continue
		}
		switch name {
		case "chest":
			if joined[p] {
				continue
			}
			q := p
			if strings.Contains(s, "north") || strings.Contains(s, "south") {
				q[0]++
			} else {
				q[2]++
			}
			one := func(a, o [3]int, lead uint8, pair bool) {
				d := map[string]any{"id": "Chest", "Items": []map[string]any{}, "Findable": uint8(0)}
				if pair {
					d["pairx"], d["pairz"], d["pairlead"] = int32(o[0]), int32(o[2]), lead
				}
				joined[a] = true
				add(a, d)
			}
			if at[q] == s && !joined[q] {
				one(p, q, 1, true)
				one(q, p, 0, true)
			} else {
				one(p, q, 0, false)
			}
		case "barrel":
			add(p, map[string]any{"id": "Barrel", "Items": []map[string]any{}, "Findable": uint8(0)})
		case "furnace":
			add(p, map[string]any{"id": "Furnace", "Items": []map[string]any{}, "BurnTime": int16(0), "CookTime": int16(0), "BurnDuration": int16(0), "StoredXPInt": int32(0)})
		case "hopper":
			add(p, map[string]any{"id": "Hopper", "Items": []map[string]any{}, "TransferCooldown": int32(0)})
		case "cauldron":
			add(p, map[string]any{"id": "Cauldron", "Items": []map[string]any{}, "PotionId": int16(-1), "PotionType": int16(-1)})
		}
	}
	db := must(mcdb.Open(dir))
	for p, c := range cols {
		if err := db.StoreColumn(p, world.Overworld, c); err != nil {
			log.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		log.Fatal(err)
	}
	// World settings.
	file := filepath.Join(dir, "level.dat")
	l := must(leveldat.ReadFile(file))
	var d leveldat.Data
	if err := l.Unmarshal(&d); err != nil {
		log.Fatal(err)
	}
	d.LevelName = "Red Barn Farm"
	d.FlatWorldLayers = `{"biome_id":1,"block_layers":[{"block_name":"minecraft:bedrock","count":1},{"block_name":"minecraft:dirt","count":2},{"block_name":"minecraft:grass_block","count":1}],"encoding_version":6,"preset_id":"ClassicFlat","structure_options":null,"world_version":"version.post_1_18"}` + "\n"
	d.Generator, d.GameType, d.Difficulty = 2, 1, 0
	d.CheatsEnabled, d.CommandsEnabled = true, true
	d.SpawnX, d.SpawnY, d.SpawnZ, d.SpawnRadius = 63, ground+1, 108, 0
	d.LimitedWorldOriginX, d.LimitedWorldOriginY, d.LimitedWorldOriginZ = d.SpawnX, d.SpawnY, d.SpawnZ
	d.Time, d.RainLevel, d.LightningLevel, d.RainTime, d.LightningTime = 1000, 0, 0, 100000, 100000
	d.ShowCoordinates = true
	// An older version number than today's, so any up-to-date game opens it and upgrades it itself.
	d.LastOpenedWithVersion, d.MinimumCompatibleClientVersion = []int32{1, 26, 30, 0, 0}, []int32{1, 26, 30, 0, 0}
	d.InventoryVersion, d.NetworkVersion, d.StorageVersion = "1.26.30", network, 10
	if err := l.Marshal(d); err != nil {
		log.Fatal(err)
	}
	if err := l.WriteFile(file); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "levelname.txt"), []byte(d.LevelName), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("blocks", len(at), "containers", entities, "chunks", len(cols))
}
