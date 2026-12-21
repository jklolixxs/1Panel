package router

func commonGroups() []CommonRouter {
	return []CommonRouter{
		&BaseRouter{},
		&BackupRouter{},
		&LogRouter{},
		&SettingRouter{},
		&XrayRouter{},
		&CommandRouter{},
		&GroupRouter{},
		&ScriptRouter{},
		&RuntimeDiagnosticsRouter{},
		&PanelMCPRouter{},
	}
}
