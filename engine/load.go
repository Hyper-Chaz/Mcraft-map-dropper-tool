package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxUnpacked = 6 << 30
	maxEntries  = 400000
)

// LoadMap opens a downloaded map of any supported kind. dir is an empty working folder.
func LoadMap(file, name, dir string, area Area, progress func(string)) (*Volume, error) {
	head := make([]byte, 8)
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	n, _ := io.ReadFull(f, head)
	f.Close()
	base := strings.TrimSuffix(name, filepath.Ext(name))
	switch {
	case n >= 4 && string(head[:4]) == "PK\x03\x04":
	case n >= 4 && string(head[:4]) == "Rar!":
		return nil, errors.New("this map is a .rar file. Unpack it on your phone, zip the world folder, and open the .zip")
	case n >= 2 && head[0] == '7' && head[1] == 'z':
		return nil, errors.New("this map is a .7z file. Unpack it on your phone, zip the world folder, and open the .zip")
	case strings.HasSuffix(strings.ToLower(name), ".mcstructure"):
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		v, err := loadStructure(b)
		if v != nil {
			v.Name = base
		}
		return v, err
	default:
		return nil, errors.New("this isn't a map file. Use a .mcworld, .zip or .mcstructure")
	}
	progress("Unpacking")
	root, err := unpack(file, dir, 0)
	if err != nil {
		return nil, err
	}
	var v *Volume
	if st, e := os.Stat(filepath.Join(root, "db")); e == nil && st.IsDir() {
		v, err = loadBedrock(root, area, progress)
	} else {
		v, err = loadJava(root, area, progress)
	}
	if v != nil && v.Name == "" {
		v.Name = base
	}
	return v, err
}

// unpack extracts the shallowest world in the archive and returns its folder.
func unpack(file, dir string, depth int) (string, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return "", fmt.Errorf("the file is damaged or only partly downloaded (%v)", err)
	}
	defer z.Close()
	if len(z.File) > maxEntries {
		return "", errors.New("the archive has too many files")
	}
	world, found := "", false
	nested := (*zip.File)(nil)
	for _, e := range z.File {
		p := strings.ReplaceAll(e.Name, "\\", "/")
		if strings.HasPrefix(p, "__MACOSX") {
			continue
		}
		if path.Base(p) == "level.dat" {
			d := path.Dir(p)
			if !found || strings.Count(d, "/") < strings.Count(world, "/") || (d == "." && world != ".") {
				world, found = d, true
			}
		}
		if l := strings.ToLower(p); nested == nil && (strings.HasSuffix(l, ".mcworld") || strings.HasSuffix(l, ".mctemplate") || strings.HasSuffix(l, ".zip")) {
			nested = e
		}
	}
	if !found {
		if nested != nil && depth < 2 {
			tmp := filepath.Join(dir, fmt.Sprintf("nested%d.zip", depth))
			var left int64 = maxUnpacked
			if err := extract(nested, tmp, &left); err != nil {
				return "", err
			}
			defer os.Remove(tmp)
			return unpack(tmp, dir, depth+1)
		}
		return "", errors.New("there's no Minecraft world in this file (no level.dat). It may be a texture pack, a mod or an add-on")
	}
	out := filepath.Join(dir, "world")
	prefix := ""
	if world != "." {
		prefix = world + "/"
	}
	var left int64 = maxUnpacked
	for _, e := range z.File {
		p := strings.ReplaceAll(e.Name, "\\", "/")
		if !strings.HasPrefix(p, prefix) || strings.HasSuffix(p, "/") {
			continue
		}
		rel := strings.TrimPrefix(p, prefix)
		if !filepath.IsLocal(rel) {
			continue
		}
		// Only the parts that are read: level.dat, the name, the Bedrock database and Java region files.
		l := strings.ToLower(rel)
		if !(rel == "level.dat" || l == "levelname.txt" || strings.HasPrefix(l, "db/") || (strings.HasSuffix(l, ".mca") && strings.Contains(l, "region/")) || (strings.HasSuffix(l, ".mcr") && strings.Contains(l, "region/"))) {
			continue
		}
		dst := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := extract(e, dst, &left); err != nil {
			return "", err
		}
	}
	return out, nil
}

func extract(e *zip.File, dst string, left *int64) error {
	r, err := e.Open()
	if err != nil {
		return fmt.Errorf("could not unpack %s: %w", path.Base(e.Name), err)
	}
	defer r.Close()
	w, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, err := io.Copy(w, io.LimitReader(r, *left+1))
	*left -= n
	if e2 := w.Close(); err == nil {
		err = e2
	}
	if err == nil && *left < 0 {
		err = errors.New("the unpacked map is larger than 6 GB")
	}
	return err
}

// Area limits which chunks are read: Radius chunks around a centre, or everything when Radius is 0.
type Area struct {
	Auto   bool
	CX, CZ int32 // block coordinates
	Radius int32 // chunks
}

func (a Area) has(cx, cz int32) bool {
	if a.Radius <= 0 {
		return true
	}
	dx, dz := cx-(a.CX>>4), cz-(a.CZ>>4)
	return dx >= -a.Radius && dx < a.Radius && dz >= -a.Radius && dz < a.Radius
}

// resolve picks the area once the chunk list and spawn point are known.
func (a Area) resolve(chunks [][2]int32, spawn [3]int32) Area {
	if !a.Auto {
		return a
	}
	if len(chunks) <= 400 {
		return Area{}
	}
	in := Area{CX: spawn[0], CZ: spawn[2], Radius: 8}
	for _, c := range chunks {
		if in.has(c[0], c[1]) {
			return in
		}
	}
	var sx, sz int64
	for _, c := range chunks {
		sx, sz = sx+int64(c[0]), sz+int64(c[1])
	}
	return Area{CX: int32(sx/int64(len(chunks))) << 4, CZ: int32(sz/int64(len(chunks))) << 4, Radius: 8}
}
