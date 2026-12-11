package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/model"
	"github.com/xmdhs/boxpilot/internal/storage"
)

type dialogState struct {
	rev               *ui.Signal[uint64]
	errorText         string
	errorOpen         *ui.Signal[bool]
	confirmOpen       *ui.Signal[bool]
	confirmTitle      string
	confirmMessage    string
	confirmButtonText string
	confirmAction     func()
}

func newDialogState() dialogState {
	return dialogState{
		rev:         ui.NewSignal(uint64(0)),
		errorOpen:   ui.NewSignal(false),
		confirmOpen: ui.NewSignal(false),
	}
}

type logViewState struct {
	query  *ui.Signal[string]
	level  *ui.Signal[string]
	paused *ui.Signal[bool]
	frozen []model.LogEntry
}

func newLogViewState() logViewState {
	return logViewState{
		query:  ui.NewSignal(""),
		level:  ui.NewSignal("all"),
		paused: ui.NewSignal(false),
	}
}

type toolState struct {
	rev      *ui.Signal[uint64]
	mode     *ui.Signal[string]
	url      *ui.Signal[string]
	server   *ui.Signal[string]
	outbound string
	runtime  string
	serial   *ui.Signal[bool]
	http3    *ui.Signal[bool]
	quality  *daemon.NetworkQualityTestProgress
	stun     *daemon.STUNTestProgress
	err      string
}

func newToolState() toolState {
	return toolState{
		rev:     ui.NewSignal(uint64(0)),
		mode:    ui.NewSignal("quality"),
		url:     ui.NewSignal("https://mensura.cdn-apple.com/api/v1/gm/config"),
		server:  ui.NewSignal("stun.voipgate.com:3478"),
		runtime: "20",
		serial:  ui.NewSignal(false),
		http3:   ui.NewSignal(false),
	}
}

type coreManagerState struct {
	rev            *ui.Signal[uint64]
	installed      []core.Installed
	profiles       []core.Profile
	releases       []core.Release
	releaseChoice  *ui.Signal[string]
	releaseChannel string
	state          core.State
	profileID      string
	apiReplace     bool
	cpuGroups      []core.CPUCoreGroup
	cpuChoice      string
	downloadDone   int64
	downloadTotal  int64
	managerOpen    *ui.Signal[bool]
	externalBinary *ui.Signal[string]
}

func newCoreManagerState(s storage.Settings) coreManagerState {
	cpuChoice := s.CPUCoreChoice
	if cpuChoice == "" {
		cpuChoice = "auto"
	}
	return coreManagerState{
		rev:            ui.NewSignal(uint64(0)),
		releaseChoice:  ui.NewSignal(""),
		releaseChannel: "stable",
		cpuChoice:      cpuChoice,
		managerOpen:    ui.NewSignal(s.CorePath == ""),
		externalBinary: ui.NewSignal(""),
	}
}

// serverDraft 仅在服务器表单打开期间存在，关闭后置 nil 释放表单与凭据信号。
type serverDraft struct {
	id          *ui.Signal[string]
	name        *ui.Signal[string]
	url         *ui.Signal[string]
	secret      *ui.Signal[string]
	remember    *ui.Signal[string]
	httpConsent *ui.Signal[bool]
	fileConsent *ui.Signal[bool]
	loading     *ui.Signal[bool]
}

func newServerDraft(id string) *serverDraft {
	return &serverDraft{
		id:          ui.NewSignal(id),
		name:        ui.NewSignal(""),
		url:         ui.NewSignal("http://127.0.0.1:9090"),
		secret:      ui.NewSignal(""),
		remember:    ui.NewSignal("session"),
		httpConsent: ui.NewSignal(false),
		fileConsent: ui.NewSignal(false),
		loading:     ui.NewSignal(false),
	}
}

type serverEditorState struct {
	open  *ui.Signal[bool]
	draft *serverDraft
	seq   uint64
}

func newServerEditorState() serverEditorState {
	return serverEditorState{
		open: ui.NewSignal(false),
	}
}

// profileDraft 仅在配置编辑器打开期间存在，关闭后置 nil 释放大配置文本。
type profileDraft struct {
	id                 string
	typ                string
	name               *ui.Signal[string]
	content            *ui.Signal[string]
	remoteURL          *ui.Signal[string]
	autoUpdate         *ui.Signal[bool]
	autoUpdateInterval *ui.Signal[string]
	lastUpdated        time.Time
	dirty              bool
}

func newProfileDraft(typ string) *profileDraft {
	return &profileDraft{
		typ:                typ,
		name:               ui.NewSignal(""),
		content:            ui.NewSignal(""),
		remoteURL:          ui.NewSignal(""),
		autoUpdate:         ui.NewSignal(false),
		autoUpdateInterval: ui.NewSignal(""),
	}
}

type profileEditorState struct {
	open  *ui.Signal[bool]
	draft *profileDraft
}

func newProfileEditorState() profileEditorState {
	return profileEditorState{
		open: ui.NewSignal(false),
	}
}
