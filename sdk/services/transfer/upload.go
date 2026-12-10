// SPDX-FileCopyrightText: © 2025 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// ErrAddRequired is returned when uploading into a READY entity without add mode.
var ErrAddRequired = errors.New("entity is READY: uploading into it requires add mode")

// ErrAddNotSupported is returned when Core refuses to move a READY entity back to UPLOADING
// (servers released before that transition was allowed).
var ErrAddNotSupported = errors.New("this server does not support adding files to a READY entity")

// ErrFilesExist is returned, in add mode without overwrite, when files to upload already exist.
var ErrFilesExist = errors.New("files already exist")

// maxListedCollisions limits the existing files named in the collision error.
const maxListedCollisions = 10

// maxStatusFiles is the most entries written in status.files (recorded by clients, not by Core):
// longer lists are written empty, the convention for "no cached list, fetch from the source".
const maxStatusFiles = 100

// Upload performs:
//   - entity creation (if ID is empty) in the CREATED state, with spec.path from Core
//   - checks on path and (add mode) files already in the folder, before changing anything
//   - UPLOADING: used as is when already there, otherwise entered with the upload action; Core assigns
//     or validates spec.path, the upload target
//   - file/directory upload to spec.path
//   - transition to READY with files[] attached (merged with the existing ones in add mode), ERROR on failure
func (s *TransferService) Upload(ctx context.Context, endpoint string, req UploadRequest) (*UploadResult, error) {
	if req.Input == "" {
		return nil, errors.New("missing required input file or directory")
	}
	if endpoint != "projects" && req.Project == "" {
		return nil, errors.New("project is mandatory for non-project resources")
	}
	if req.Add && req.ID == "" {
		return nil, errors.New("add mode requires the id of an existing entity")
	}
	if req.Overwrite && !req.Add {
		return nil, errors.New("overwrite applies only in add mode")
	}

	st, err := os.Stat(req.Input)
	if err != nil {
		return nil, fmt.Errorf("cannot access input: %w", err)
	}

	// 1) Create the entity if ID is empty.
	entityID := req.ID
	if entityID == "" {
		entityIDPtr, err := s.createEntity(ctx, &req)
		if err != nil {
			return nil, fmt.Errorf("failed to create entity: %w", err)
		}
		entityID = *entityIDPtr
	}

	// 2) Retrieve the entity.
	getURL := s.http.BuildURL(req.Project, endpoint, entityID, nil)
	body, _, err := s.http.Do(ctx, "GET", getURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve entity info: %w", err)
	}
	var entity map[string]interface{}
	if err := json.Unmarshal(body, &entity); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// 3) READY content is changed only in add mode. Every other state is up to Core.
	state := entityState(entity)
	if state == "READY" && !req.Add {
		return nil, ErrAddRequired
	}

	// 4) Check spec.path, when set: s3, a folder in add mode or for a directory.
	pathStr := entitySpecPath(entity)
	if err := checkUploadTarget(pathStr, st.IsDir(), req.Add); err != nil {
		return nil, err
	}

	// 5) Add mode: files already in the folder fail the upload, unless overwrite.
	remoteCount := 0
	if req.Add {
		parsedPath, _ := ParsePath(pathStr)
		remoteCount, err = s.checkCollisions(ctx, parsedPath, req.Input, st, req.Overwrite)
		if err != nil {
			return nil, err
		}
	}

	// 6) Helper: update the given status fields in Core.
	update := func(status map[string]interface{}) error {
		if _, _, err := s.updateStatus(ctx, req.Project, endpoint, entityID, entity, status); err != nil {
			return fmt.Errorf("failed to update entity status with %v: %w", status, err)
		}
		return nil
	}
	fail := func(cause error) (*UploadResult, error) {
		if err := update(map[string]interface{}{"state": "ERROR", "message": cause.Error()}); err != nil {
			return nil, fmt.Errorf("%w (setting ERROR failed too: %v)", cause, err)
		}
		return nil, cause
	}

	// 7) Enter UPLOADING. An entity already UPLOADING is used as is: a state, not a lock. Otherwise
	// perform the upload action and continue only when Core answers UPLOADING, with spec.path
	// assigned or validated.
	if state != "UPLOADING" {
		updated, err := s.performUpload(ctx, req.Project, endpoint, entityID, entity)
		if err != nil {
			if state == "READY" && errors.Is(err, errInvalidTransition) {
				return nil, ErrAddNotSupported
			}
			return nil, err
		}
		entity = updated
		if got := entityState(entity); got != "UPLOADING" {
			return nil, fmt.Errorf("entity is %s after the upload action, expected UPLOADING", got)
		}
	}

	// 8) Upload target: spec.path, assigned by Core on UPLOADING when empty. Servers that do not
	// assign it leave nowhere to upload (updates never change spec).
	pathStr = entitySpecPath(entity)
	if pathStr == "" {
		return fail(errors.New("entity has no spec.path and the server did not assign one on UPLOADING"))
	}
	if err := checkUploadTarget(pathStr, st.IsDir(), req.Add); err != nil {
		return fail(err)
	}
	parsedPath, _ := ParsePath(pathStr)

	// 9) Upload.
	var files []map[string]interface{}
	if st.IsDir() {
		_, files, err = UploadS3Dir(s.s3, ctx, parsedPath, req.Input, req.Verbose)
	} else {
		// Into a folder the file keeps its name; a file path is the file itself.
		targetKey, relPath := parsedPath.Path, ""
		if strings.HasSuffix(parsedPath.Path, "/") {
			relPath = st.Name()
			targetKey = parsedPath.Path + relPath
		}
		_, files, err = UploadS3File(s.s3, ctx, parsedPath.Host, targetKey, req.Input, req.Verbose)
		for _, f := range files {
			f["path"] = relPath
		}
	}
	if err != nil {
		return fail(fmt.Errorf("upload failed: %w", err))
	}

	// 10) State → READY + files. Add mode merges into the files already listed. status.files is a
	// cache: written only when complete and within maxStatusFiles, otherwise empty (no cached list,
	// fetch from the source), never partial or stale.
	current, _ := entity["status"].(map[string]interface{})
	listed, _ := current["files"].([]interface{})
	complete := true
	if req.Add {
		if len(listed) > 0 {
			files = mergeFiles(listed, files)
		} else if remoteCount > 0 {
			// no cached list for a folder with content: the merged list would miss those files
			complete = false
		}
	}
	statusFiles := []map[string]interface{}{}
	switch {
	case !complete:
		infof("the folder files are not listed in status.files: leaving it empty")
	case len(files) > maxStatusFiles:
		infof("%d files exceed the %d listed in status.files: leaving it empty", len(files), maxStatusFiles)
	default:
		statusFiles = files
	}
	// a failure message from an earlier upload no longer applies: nil removes it
	if err := update(map[string]interface{}{"state": "READY", "files": statusFiles, "message": nil}); err != nil {
		return &UploadResult{ArtifactID: entityID, Files: files}, fmt.Errorf("upload succeeded but failed to update status: %w", err)
	}

	return &UploadResult{ArtifactID: entityID, Files: files}, nil
}

// errInvalidTransition marks a transition refused by the Core FSM.
var errInvalidTransition = errors.New("invalid transition")

// performUpload performs the upload action on the entity and returns the entity Core answers.
// Servers without lifecycle actions for the entity get the state change as a status update.
func (s *TransferService) performUpload(ctx context.Context, project, endpoint, id string, entity map[string]interface{}) (map[string]interface{}, error) {
	actionURL := s.http.BuildURL(project, endpoint, id, nil) + "/upload"
	body, code, err := s.http.Do(ctx, "POST", actionURL, nil)
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		body, code, err = s.updateStatus(ctx, project, endpoint, id, entity, map[string]interface{}{"state": "UPLOADING"})
	}
	if err != nil {
		if code == http.StatusBadRequest && strings.Contains(err.Error(), "Invalid transition") {
			return nil, fmt.Errorf("%w: %v", errInvalidTransition, err)
		}
		return nil, fmt.Errorf("upload action failed: %w", err)
	}
	var updated map[string]interface{}
	if err := json.Unmarshal(body, &updated); err != nil || updated == nil {
		return nil, fmt.Errorf("failed to parse upload action response: %v", err)
	}
	return updated, nil
}

// updateStatus updates the given status fields of the entity, a nil value removes one, and returns
// Core's answer. It PATCHes only the status (merge patch, Core >= 0.16.1); servers without PATCH
// get the whole entity with the merged status as a PUT. The entity map is not modified.
func (s *TransferService) updateStatus(ctx context.Context, project, endpoint, id string, entity map[string]interface{}, status map[string]interface{}) ([]byte, int, error) {
	url := s.http.BuildURL(project, endpoint, id, nil)

	// the fields Core validates on every update, and the status patch
	patch := map[string]interface{}{"status": status}
	for _, k := range []string{"id", "name", "kind", "project"} {
		if v, ok := entity[k]; ok {
			patch[k] = v
		}
	}
	payload, err := json.Marshal(patch)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to marshal status patch: %w", err)
	}
	body, code, err := s.http.Do(ctx, "PATCH", url, payload)
	if code != http.StatusMethodNotAllowed && code != http.StatusNotFound {
		return body, code, err
	}

	// no PATCH: PUT the whole entity with the merged status
	current, _ := entity["status"].(map[string]interface{})
	merged := MergeMaps(current, status, MergeConfig{})
	for k, v := range status {
		if v == nil {
			delete(merged, k)
		}
	}
	copied := make(map[string]interface{}, len(entity))
	for k, v := range entity {
		copied[k] = v
	}
	copied["status"] = merged
	payload, err = json.Marshal(copied)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to marshal entity: %w", err)
	}
	return s.http.Do(ctx, "PUT", url, payload)
}

// entityState returns status.state, empty when missing.
func entityState(entity map[string]interface{}) string {
	status, _ := entity["status"].(map[string]interface{})
	state, _ := status["state"].(string)
	return state
}

// entitySpecPath returns spec.path, empty when missing.
func entitySpecPath(entity map[string]interface{}) string {
	spec, _ := entity["spec"].(map[string]interface{})
	path, _ := spec["path"].(string)
	return path
}

// checkUploadTarget validates spec.path for an upload: when set it must be s3; adding files or a
// directory needs a folder (ending with "/"); add mode needs the path to be set.
func checkUploadTarget(path string, isDir bool, add bool) error {
	if path == "" {
		if add {
			return errors.New("entity has no spec.path: there is no folder to add files to")
		}
		return nil
	}
	parsed, err := ParsePath(path)
	if err != nil {
		return fmt.Errorf("invalid path in entity: %w", err)
	}
	if parsed.Scheme != "s3" {
		return fmt.Errorf("only s3 scheme is supported for upload, spec.path is %s", path)
	}
	if strings.HasSuffix(path, "/") {
		return nil
	}
	if add {
		return fmt.Errorf("spec.path %s is a single file, not a folder: files can be added only to a folder", path)
	}
	if isDir {
		return fmt.Errorf("spec.path %s is a single file, not a folder: cannot upload a directory into it", path)
	}
	return nil
}

// checkCollisions fails when files to upload already exist in the target folder, unless overwrite
// (then it warns). It returns the number of objects already in the folder.
func (s *TransferService) checkCollisions(ctx context.Context, target *ParsedPath, input string, st os.FileInfo, overwrite bool) (int, error) {
	keys, err := localUploadKeys(input, st, target.Path)
	if err != nil {
		return 0, err
	}
	remote, err := s.s3.ListFilesAll(ctx, target.Host, target.Path)
	if err != nil {
		return 0, fmt.Errorf("failed to list existing files: %w", err)
	}
	present := make(map[string]bool, len(remote))
	for _, f := range remote {
		present[f.Path] = true
	}

	var existing []string
	for _, k := range keys {
		if present[k] {
			existing = append(existing, strings.TrimPrefix(k, target.Path))
		}
	}
	if len(existing) == 0 {
		return len(remote), nil
	}
	if overwrite {
		warnf("replacing %d existing files in s3://%s/%s", len(existing), target.Host, target.Path)
		return len(remote), nil
	}

	listed := existing
	more := ""
	if len(listed) > maxListedCollisions {
		listed = listed[:maxListedCollisions]
		more = fmt.Sprintf(" and %d more", len(existing)-maxListedCollisions)
	}
	return len(remote), fmt.Errorf("%w in s3://%s/%s (%d): %s%s",
		ErrFilesExist, target.Host, target.Path, len(existing), strings.Join(listed, ", "), more)
}

// mergeFiles merges added files into the existing status.files by path: same path replaces, new
// paths are appended.
func mergeFiles(existing []interface{}, added []map[string]interface{}) []map[string]interface{} {
	var out []map[string]interface{}
	index := map[string]int{}
	for _, item := range existing {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if p, ok := m["path"].(string); ok {
			index[p] = len(out)
		}
		out = append(out, m)
	}
	for _, f := range added {
		p, _ := f["path"].(string)
		if i, ok := index[p]; ok {
			out[i] = f
			continue
		}
		index[p] = len(out)
		out = append(out, f)
	}
	return out
}

func (s *TransferService) createEntity(ctx context.Context, req *UploadRequest) (*string, error) {

	// getRunKey func...retrieve the key from the run
	getRunKey := func() (string, error) {
		runID := viper.GetString(RunId)
		if runID == "" {
			return "", nil
		}

		url := s.http.BuildURL(req.Project, TranslateEndpoint("run"), runID, nil)
		bodyRun, _, err := s.http.Do(ctx, "GET", url, nil)
		if err != nil {
			return "", err
		}

		var run map[string]interface{}
		if err := json.Unmarshal(bodyRun, &run); err != nil {
			return "", err
		}

		if v, ok := run["key"].(string); ok && v != "" {
			return v, nil
		}
		return "", fmt.Errorf("run key not found in response")
	}

	// add a new relations in metadata
	addRelationship := func(entityMap map[string]interface{}, relType, dest string) {
		// Ensure metadata exists.
		meta, ok := entityMap["metadata"].(map[string]interface{})
		if !ok {
			meta = make(map[string]interface{})
			entityMap["metadata"] = meta
		}

		// Ensure relationships exists.
		rels, ok := meta["relationships"].([]map[string]interface{})
		if !ok {
			rels = []map[string]interface{}{}
		}

		// Add the new relationship.
		rels = append(rels, map[string]interface{}{
			"type": relType,
			"dest": dest,
		})

		meta["relationships"] = rels
	}

	runKey, err := getRunKey()
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve run: %w", err)
	}
	if req.Name == "" {
		return nil, errors.New("name is required when creating a new entity")
	}
	bucket := req.Bucket
	if bucket == "" {
		bucket = "datalake" // Backward compatibility.
	}

	entityID := UUIDv4NoDash()

	path, err := s.getUploadPath(ctx, TranslateEndpoint(req.Resource), entityID, req.Name, req)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve upload path: %w", err)
	}

	entity := map[string]interface{}{
		"id":      entityID,
		"project": req.Project,
		"kind":    req.Resource,
		"name":    req.Name,
		"spec": map[string]interface{}{
			"path": *path,
		},
		"status": map[string]interface{}{
			"state": "CREATED",
		},
	}

	// Add lineage relationship
	if runKey != "" {
		addRelationship(entity, "produced_by", runKey)
	}

	payload, err := json.Marshal(entity)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal entity creation payload: %w", err)
	}

	endpoint := TranslateEndpoint(req.Resource)
	createURL := s.http.BuildURL(req.Project, endpoint, "", nil)

	if _, _, err = s.http.Do(ctx, "POST", createURL, payload); err != nil {
		return nil, fmt.Errorf("failed to create entity: %w", err)
	}

	return &entityID, nil
}

func (s *TransferService) getUploadPath(ctx context.Context, endpoint string, entityID string, entityName string, req *UploadRequest) (*string, error) {
	postURL := s.http.BuildURL(req.Project, endpoint, entityID, nil) + "/files/upload"
	params := url.Values{}
	if entityName != "" {
		params.Add("name", entityName)
	}
	if len(params) > 0 {
		postURL += "?" + params.Encode()
	}
	body, _, err := s.http.Do(ctx, "POST", postURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve entity info: %w", err)
	}
	var uploadInfo map[string]interface{}
	if err := json.Unmarshal(body, &uploadInfo); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	pathStr, ok := uploadInfo["path"].(string)
	if !ok {
		return nil, errors.New("missing or invalid path field")
	}
	return &pathStr, nil
}
