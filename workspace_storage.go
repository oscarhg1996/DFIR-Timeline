package main

import (
	"fmt"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

// openConfiguredIncidentStore loads the storage preference
// and opens only the configured investigation location.
func openConfiguredIncidentStore(
	configDirectory string,
) (*incident.Store, error) {
	configStore, err := storageconfig.NewStore(
		configDirectory,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"initialize storage configuration: %w", err,
		)
	}

	config, err := configStore.Load()

	if err != nil {
		return nil, fmt.Errorf(
			"load storage configuration: %w", err,
		)
	}

	return openSelectedIncidentStore(
		config,
		configDirectory,
		incident.DefaultStorageDirectory,
		incident.OpenDefaultStore,
	)
}

// openSelectedIncidentStore separates configuration decisions
// from platform-default storage provisioning.
func openSelectedIncidentStore(
	config storageconfig.Config,
	configDirectory string,
	defaultDirectory func() (string, error),
	openDefault func() (*incident.Store, error),
) (*incident.Store, error) {
	if err := storageconfig.Validate(config); err != nil {
		return nil, err
	}

	if config.Mode == storageconfig.ModeDefault {
		return openDefault()
	}

	defaultRoot, err := defaultDirectory()

	if err != nil {
		return nil, err
	}

	if err := storageconfig.InspectLocation(
		config.Directory,
	); err != nil {
		return nil, fmt.Errorf(
			"validate custom storage: %w", err,
		)
	}

	if err := storageconfig.ValidatePhysicalSeparation(
		config.Directory,
		configDirectory,
		defaultRoot,
		"",
	); err != nil {
		return nil, fmt.Errorf(
			"validate storage separation: %w", err,
		)
	}

	if err := storageconfig.ValidateLocation(
		config.Directory,
	); err != nil {
		return nil, fmt.Errorf(
			"validate storage write access: %w", err,
		)
	}

	return incident.OpenStore(config.Directory)
}
