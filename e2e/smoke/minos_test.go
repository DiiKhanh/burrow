//go:build smoke

package smoke

import (
	"bytes"
	"context"
	"debug/macho"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DiiKhanh/burrow/internal/appconfig"
	"github.com/DiiKhanh/burrow/internal/mole"
)

// Load commands that say the oldest macOS a binary runs on, with where in
// each the version is. debug/macho does not decode them.
const (
	loadCmdVersionMinMacOSX = 0x24
	versionMinOffset        = 8
	loadCmdBuildVersion     = 0x32
	buildVersionMinOSOffset = 12
)

// macOS refuses to open an app whose binary was built for a newer version,
// whatever its Info.plist says.
func TestAppBinariesRunOnTheDeclaredMacOS(t *testing.T) {
	config, err := appconfig.Load(context.Background(), "../..")
	if err != nil {
		t.Fatal(err)
	}
	declared, err := packVersion(config.MinimumSystemVersion)
	if err != nil {
		t.Fatalf("macos.minimumSystemVersion: %v", err)
	}

	var checked []string
	err = filepath.WalkDir(app, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		required, err := requiredVersions(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for _, v := range required {
			if v > declared {
				t.Errorf("%s needs macOS %s, newer than the declared %s",
					path, unpackVersion(v), config.MinimumSystemVersion)
			}
		}
		if len(required) > 0 {
			checked = append(checked, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A check that found no binaries would pass for the wrong reason.
	for _, want := range []string{
		executable,
		filepath.Join(resources, mole.Dir, mole.StatusPath),
		filepath.Join(resources, mole.Dir, mole.AnalyzePath),
	} {
		if !slices.Contains(checked, filepath.Clean(want)) {
			t.Errorf("%s was not checked: checked %v", want, checked)
		}
	}
}

// requiredVersions returns the oldest macOS each architecture of the Mach-O
// file at path runs on, and nothing for any other file.
func requiredVersions(path string) ([]uint32, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // reading only

	var magic [4]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, nil // too short to be a binary
		}
		return nil, err
	}
	var files []*macho.File
	switch {
	case bytes.Equal(magic[:], []byte{0xcf, 0xfa, 0xed, 0xfe}):
		file, err := macho.NewFile(f)
		if err != nil {
			return nil, err
		}
		files = []*macho.File{file}
	case bytes.Equal(magic[:], []byte{0xca, 0xfe, 0xba, 0xbe}):
		fat, err := macho.NewFatFile(f)
		if err != nil {
			return nil, err
		}
		for _, arch := range fat.Arches {
			files = append(files, arch.File)
		}
	default:
		return nil, nil
	}

	versions := make([]uint32, 0, len(files))
	for _, file := range files {
		v, err := minimumMacOS(file)
		if err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, nil
}

func minimumMacOS(file *macho.File) (uint32, error) {
	for _, load := range file.Loads {
		raw := load.Raw()
		switch file.ByteOrder.Uint32(raw) {
		case loadCmdBuildVersion:
			return file.ByteOrder.Uint32(raw[buildVersionMinOSOffset:]), nil
		case loadCmdVersionMinMacOSX:
			return file.ByteOrder.Uint32(raw[versionMinOffset:]), nil
		}
	}
	return 0, errors.New("the binary does not say which macOS it needs")
}

// packVersion turns "13.0" or "13.0.1" into Mach-O's xxxx.yy.zz form.
func packVersion(version string) (uint32, error) {
	parts := strings.Split(version, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("%q is not X.Y or X.Y.Z", version)
	}
	var packed uint32
	for i, shift := range []int{16, 8, 0} {
		if i >= len(parts) {
			break
		}
		n, err := strconv.ParseUint(parts[i], 10, 8)
		if err != nil {
			return 0, fmt.Errorf("%q is not X.Y or X.Y.Z: %w", version, err)
		}
		packed |= uint32(n) << shift
	}
	return packed, nil
}

func unpackVersion(v uint32) string {
	return fmt.Sprintf("%d.%d.%d", v>>16, v>>8&0xff, v&0xff)
}
