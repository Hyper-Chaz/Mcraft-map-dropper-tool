package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// Places the player has named, and buttons that run a few commands at once.

// Place is a spot in the world worth going back to. Y is where feet go.
type Place struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	X    int32  `json:"x"`
	Y    int32  `json:"y"`
	Z    int32  `json:"z"`
}

// Button runs commands. {who} stands for whoever's picked.
type Button struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Lines []string `json:"lines"`
}

func (s *studio) placesPost(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Do, ID, Name string
		X, Y, Z      int32
		Lines        []string
	}
	reply := func(err error) {
		v := map[string]any{}
		if err != nil {
			v["error"] = err.Error()
		}
		_ = json.NewEncoder(w).Encode(v)
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&q); err != nil {
		reply(err)
		return
	}
	q.Name = strings.TrimSpace(q.Name)
	if len([]rune(q.Name)) > 40 {
		q.Name = string([]rune(q.Name)[:40])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/w/place" {
		m := s.world()
		i := slices.IndexFunc(m.Places, func(p Place) bool { return p.ID == q.ID })
		switch {
		case q.Do == "drop" && i >= 0:
			m.Places = slices.Delete(m.Places, i, i+1)
		case q.Name == "":
			reply(errors.New("Give it a name first."))
			return
		case i >= 0:
			m.Places[i].Name = q.Name
		case len(m.Places) >= 100:
			reply(errors.New("That's as many places as fit. Remove one first."))
			return
		default:
			m.Places = append(m.Places, Place{newID(), q.Name, q.X, max(-64, min(319, q.Y)), q.Z})
		}
		s.save()
		reply(nil)
		return
	}
	i := slices.IndexFunc(s.conf.Buttons, func(b Button) bool { return b.ID == q.ID })
	if q.Do == "drop" {
		if i >= 0 {
			s.conf.Buttons = slices.Delete(s.conf.Buttons, i, i+1)
		}
		s.saveConf()
		reply(nil)
		return
	}
	var l []string
	for _, c := range q.Lines {
		if c = strings.TrimSpace(unseen.ReplaceAllString(c, " ")); c != "" && c != "/" {
			if !strings.HasPrefix(c, "/") {
				c = "/" + c
			}
			l = append(l, c)
		}
	}
	switch {
	case q.Name == "":
		reply(errors.New("Give the button a name first."))
		return
	case len(l) == 0:
		reply(errors.New("Add at least one command."))
		return
	case len(l) > 30:
		reply(errors.New("A button can hold up to 30 commands."))
		return
	case i >= 0:
		s.conf.Buttons[i].Name, s.conf.Buttons[i].Lines = q.Name, l
	case len(s.conf.Buttons) >= 40:
		reply(errors.New("That's as many buttons as fit. Remove one first."))
		return
	default:
		s.conf.Buttons = append(s.conf.Buttons, Button{newID(), q.Name, l})
	}
	s.saveConf()
	reply(nil)
}

// kits are sets of things to hand out in one go.
var kits = []struct {
	Name  string   `json:"name"`
	About string   `json:"about"`
	Items []string `json:"items"` // each may end in a count
}{
	{"Netherite set", "Armour, sword and tools", []string{"netherite_helmet", "netherite_chestplate", "netherite_leggings", "netherite_boots", "netherite_sword", "netherite_pickaxe", "netherite_axe", "netherite_shovel"}},
	{"Diamond set", "Armour, sword and tools", []string{"diamond_helmet", "diamond_chestplate", "diamond_leggings", "diamond_boots", "diamond_sword", "diamond_pickaxe", "diamond_axe", "diamond_shovel"}},
	{"Iron set", "Armour, sword and tools", []string{"iron_helmet", "iron_chestplate", "iron_leggings", "iron_boots", "iron_sword", "iron_pickaxe", "iron_axe", "iron_shovel"}},
	{"Starter", "Enough for the first few days", []string{"stone_sword", "stone_pickaxe", "stone_axe", "stone_shovel", "bread 16", "torch 32", "crafting_table", "furnace", "chest 2", "oak_boat"}},
	{"Explorer", "For a long way from home", []string{"elytra", "firework_rocket 64", "ender_pearl 16", "golden_carrot 64", "torch 64", "spyglass", "compass", "water_bucket", "oak_boat"}},
	{"Archer", "Bow, crossbow and arrows", []string{"bow", "crossbow", "arrow 128", "shield", "golden_apple 8"}},
	{"Miner", "For going down", []string{"netherite_pickaxe", "netherite_shovel", "torch 128", "water_bucket", "golden_carrot 32", "ladder 32", "chest 4"}},
	{"Farmer", "Seeds, tools and animals' food", []string{"diamond_hoe", "wheat_seeds 32", "carrot 16", "potato 16", "beetroot_seeds 16", "pumpkin_seeds 8", "melon_seeds 8", "bone_meal 64", "water_bucket 1", "shears", "lead 4"}},
	{"Feast", "Good things to eat", []string{"cooked_beef 32", "golden_carrot 32", "bread 16", "cake", "cookie 32", "golden_apple 8"}},
}
