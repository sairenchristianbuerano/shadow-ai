package feedback

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/trustabl/shadow-ai/internal/owneronly"
)

const (
	// folderName is the folder inside the state folder that holds one
	// record per connector.
	folderName     = "feedback"
	maxRecordBytes = 64 << 10
)

// Save keeps r as its connector's last pass: <stateDir>/feedback/<id>.json,
// private to the user, replaced in one step. A record too large for the cap
// keeps its first endpoints and counts the rest. Call it while holding the
// state folder's lock, as a run does: two writers of one connector's record
// would share its temporary file.
func Save(stateDir string, r Record) error {
	if !idShape.MatchString(r.Connector) {
		return errors.New("feedback: the record has no valid source id")
	}
	r = r.clean()
	data, err := json.MarshalIndent(r, "", "  ")
	for err == nil && len(data) > maxRecordBytes && len(r.Endpoints) > 0 {
		cut := (len(r.Endpoints) + 1) / 2
		r.EndpointsLeftOut += cut
		r.Endpoints = r.Endpoints[:len(r.Endpoints)-cut]
		data, err = json.MarshalIndent(r, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("feedback: %w", err)
	}
	if len(data) > maxRecordBytes {
		return errors.New("feedback: the record is too large to keep")
	}
	dir := filepath.Join(stateDir, folderName)
	if err := prepareFolder(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("feedback: cannot open %s: %w", dir, err)
	}
	defer root.Close()

	name := r.Connector + ".json"
	temp := name + ".tmp"
	_ = root.Remove(temp) // a leftover of a crashed run
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("feedback: cannot write %s: %w", filepath.Join(dir, temp), err)
	}
	renamed := false
	defer func() {
		if !renamed {
			_ = f.Close()
			_ = root.Remove(temp)
		}
	}()
	if err := owneronly.File(f, filepath.Join(dir, temp)); err != nil {
		return fmt.Errorf("feedback: %w", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("feedback: cannot write %s: %w", filepath.Join(dir, temp), err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("feedback: cannot write %s: %w", filepath.Join(dir, temp), err)
	}
	if err := root.Rename(temp, name); err != nil {
		return fmt.Errorf("feedback: cannot replace %s: %w", filepath.Join(dir, name), err)
	}
	renamed = true
	return nil
}

// prepareFolder makes the records folder private when it makes it. A folder
// that is a link, or that other users can write to, is refused.
func prepareFolder(dir string) error {
	info, err := os.Lstat(dir)
	switch {
	case err == nil:
		if !info.IsDir() {
			return fmt.Errorf("feedback: %s is not a folder", dir)
		}
		if err := owneronly.CheckFolder(dir, info); err != nil {
			return fmt.Errorf("feedback: %w", err)
		}
		return nil
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("feedback: cannot make %s: %w", dir, err)
		}
		if err := owneronly.Folder(dir); err != nil {
			return fmt.Errorf("feedback: %w", err)
		}
		return nil
	}
	return fmt.Errorf("feedback: cannot use %s: %w", dir, err)
}

// Load reads the record of a connector's last pass. It returns false, and no
// error, when none is kept. A record that is not a plain file, is larger than
// 64 KiB, does not parse, holds an unknown field or names another connector is
// refused with an error that names the file.
func Load(stateDir, id string) (Record, bool, error) {
	if !idShape.MatchString(id) {
		return Record{}, false, errors.New("feedback: not a source id")
	}
	dir := filepath.Join(stateDir, folderName)
	name := id + ".json"
	path := filepath.Join(dir, name)
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Record{}, false, nil
	case err != nil:
		return Record{}, false, fmt.Errorf("feedback: cannot read %s: %w", dir, err)
	case !info.IsDir():
		return Record{}, false, fmt.Errorf("feedback: %s is not a folder", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Record{}, false, fmt.Errorf("feedback: cannot read %s: %w", dir, err)
	}
	defer root.Close()

	fi, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Record{}, false, nil
	case err != nil:
		return Record{}, false, fmt.Errorf("feedback: cannot read %s: %w", path, err)
	case !fi.Mode().IsRegular():
		return Record{}, false, fmt.Errorf("feedback: %s is not a plain file", path)
	case fi.Size() > maxRecordBytes:
		return Record{}, false, fmt.Errorf("feedback: %s is larger than 64 KiB", path)
	}
	f, err := root.Open(name)
	if err != nil {
		return Record{}, false, fmt.Errorf("feedback: cannot read %s: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRecordBytes+1))
	if err != nil {
		return Record{}, false, fmt.Errorf("feedback: cannot read %s: %w", path, err)
	}
	if len(data) > maxRecordBytes {
		return Record{}, false, fmt.Errorf("feedback: %s is larger than 64 KiB", path)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r Record
	if err := dec.Decode(&r); err != nil {
		return Record{}, false, fmt.Errorf("feedback: %s is damaged: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Record{}, false, fmt.Errorf("feedback: %s is damaged: more than one record", path)
	}
	if r.Connector != id {
		return Record{}, false, fmt.Errorf("feedback: %s holds the record of another source", path)
	}
	return r.clean(), true, nil
}
