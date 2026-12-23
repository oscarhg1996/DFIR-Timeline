package server

import (
	"errors"
	"github.com/oscarhg1996/DFIR-Timeline/internal/diagnostics"

	"github.com/oscarhg1996/DFIR-Timeline/internal/folderpicker"
	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

// StorageOptions describes the configuration loaded
// during application startup.
type StorageOptions struct {
	HuntStore       *hunt.Store
	Diagnostics     *diagnostics.Logger
	ConfigDirectory string
	ActiveConfig    *storageconfig.Config
}

func newStorageSettings(
	options StorageOptions,
	manager *sessionManager,
	incidentStore *incident.Store,
) (*storageSettings, error) {
	if manager == nil {
		return nil, errors.New("session manager unavailable")
	}

	configStore, err := storageconfig.NewStore(
		options.ConfigDirectory,
	)

	if err != nil {
		return nil, err
	}

	defaultDirectory, err := incident.DefaultStorageDirectory()

	if err != nil {
		defaultDirectory = ""
	}

	var activeConfig *storageconfig.Config
	activeDirectory := ""

	if options.ActiveConfig != nil {
		copied := *options.ActiveConfig

		if err := storageconfig.Validate(copied); err != nil {
			return nil, err
		}

		activeConfig = &copied

		if incidentStore != nil {
			switch copied.Mode {
			case storageconfig.ModeDefault:
				activeDirectory = defaultDirectory

			case storageconfig.ModeCustom:
				activeDirectory = copied.Directory
			}
		}
	}

	if incidentStore != nil && activeDirectory == "" {
		return nil, errors.New(
			"active storage configuration unavailable",
		)
	}

	inspect := func(directory string) error {
		if err := storageconfig.InspectLocation(
			directory,
		); err != nil {
			return err
		}

		return storageconfig.ValidatePhysicalSeparation(
			directory,
			options.ConfigDirectory,
			defaultDirectory,
			activeDirectory,
		)
	}

	validate := func(directory string) error {
		if err := inspect(directory); err != nil {
			return err
		}

		return storageconfig.ValidateLocation(directory)
	}

	controller := newStorageSelectionController(
		folderpicker.PickDirectory,
		inspect,
		manager.verifySession,
	)

	return &storageSettings{
		hunts:            options.HuntStore,
		restart:          newRestartCoordinator(),
		selection:        controller,
		load:             configStore.Load,
		save:             configStore.Save,
		validate:         validate,
		activeConfig:     activeConfig,
		activeDirectory:  activeDirectory,
		defaultDirectory: defaultDirectory,
		available:        incidentStore != nil,
	}, nil
}
