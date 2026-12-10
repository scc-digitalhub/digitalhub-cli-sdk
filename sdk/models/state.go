// SPDX-FileCopyrightText: © 2026 DSLab - Fondazione Bruno Kessler
//
// SPDX-License-Identifier: Apache-2.0

package models

// State is the value of status.state (Core: enums.State). Which states an entity goes through
// depends on its lifecycle, which Core defines.
type State string

const (
	StateBuilt     State = "BUILT"
	StateCancelled State = "CANCELLED"
	StateCompleted State = "COMPLETED"
	StateCreated   State = "CREATED"
	StateCreating  State = "CREATING"
	StateDeleted   State = "DELETED"
	StateDeleting  State = "DELETING"
	StateError     State = "ERROR"
	StateFsmError  State = "FSM_ERROR"
	StateIdle      State = "IDLE"
	StateNone      State = "NONE"
	StateOnline    State = "ONLINE"
	StatePending   State = "PENDING"
	StateReady     State = "READY"
	StateResume    State = "RESUME"
	StateRunError  State = "RUN_ERROR"
	StateRunning   State = "RUNNING"
	StateStop      State = "STOP"
	StateStopped   State = "STOPPED"
	StateSuccess   State = "SUCCESS"
	StateUnknown   State = "UNKNOWN"
	StateUploading State = "UPLOADING"
)
