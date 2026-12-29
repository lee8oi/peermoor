package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// World is the loaded authored vocabulary of one slice: realms, rooms,
// chartype and itemtype templates, channels, and quests. Instances
// (characters, items) are state-layer and never load here.
//
// The file layout is fixed by §7.1: one JSON array per noun, these
// six file names, no wrapper object, no comments.
type World struct {
	Realms    []Realm
	Rooms     []Room
	Chartypes []Chartype
	Itemtypes []Itemtype
	Channels  []Channel
	Quests    []Quest
}

// Load decodes the six content files in dir into a World (§7.1):
// unknown keys are an error (a typo must not silently vanish), each
// file must hold exactly one JSON document (no trailing data), and an
// omitted exit state decodes as announced (§7.2 default, normalised
// after decode). It then runs Validate (§7.5): a world with any error
// is refused — Load returns a nil World and a ValidationError whose
// message carries every validation error, one per line, for the
// builder command to print.
func Load(dir string) (*World, error) {
	w := &World{}
	steps := []struct {
		file string
		dst  any
	}{
		{"realms.json", &w.Realms},
		{"rooms.json", &w.Rooms},
		{"chartypes.json", &w.Chartypes},
		{"itemtypes.json", &w.Itemtypes},
		{"channels.json", &w.Channels},
		{"quests.json", &w.Quests},
	}
	for _, s := range steps {
		path := filepath.Join(dir, s.file)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("content: read %s: %w", path, err)
		}
		if err := decodeStrict(raw, s.dst); err != nil {
			return nil, fmt.Errorf("content: decode %s: %w", path, err)
		}
	}

	// §7.2: state defaults to announced when omitted.
	for i := range w.Rooms {
		for j := range w.Rooms[i].Exits {
			if w.Rooms[i].Exits[j].State == "" {
				w.Rooms[i].Exits[j].State = Announced
			}
		}
	}

	if errs := Validate(w); len(errs) > 0 {
		return nil, ValidationError{Errs: errs}
	}
	return w, nil
}

// decodeStrict decodes one JSON document into dst: unknown keys are
// errors at any depth (§7.1) and anything after the single top-level
// value is rejected.
func decodeStrict(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		if err != nil {
			return fmt.Errorf("trailing data: %w", err)
		}
		return errors.New("trailing data after JSON document")
	}
	return nil
}
