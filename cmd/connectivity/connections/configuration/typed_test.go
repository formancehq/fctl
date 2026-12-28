package configuration

import (
	"encoding/json"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/formancehq/fctl/v3/pkg/client/pkg/models/connectivity"
)

func typedVersion() *connectivity.ConnectorVersion {
	return &connectivity.ConnectorVersion{ConfigSchema: map[string]any{"properties": map[string]any{
		"env": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"SIZE": map[string]any{"type": "integer"}, "RATE": map[string]any{"type": "number"}, "ON": map[string]any{"type": "boolean"},
			"IDS": map[string]any{"type": "array"}, "NAME": map[string]any{"type": "string"},
		}},
		"files": map[string]any{"type": "object"},
	}}}
}

func TestSetValuesUseTheTypesOfTheConnectorSchema(t *testing.T) {
	patch := map[string]any{}
	config, err := BuildConfigureConfig(&cobra.Command{}, typedVersion(), nil, InputOptions{Patch: patch,
		SetValues: []string{"SIZE=1", "RATE=0.5", "ON=true", `IDS=["a"]`, "NAME=1"}}, nil)
	require.NoError(t, err)
	want := `{"SIZE":1,"RATE":0.5,"ON":true,"IDS":["a"],"NAME":"1"}`
	for _, values := range []any{config.Env, patch["env"]} {
		body, err := json.Marshal(values)
		require.NoError(t, err)
		require.JSONEq(t, want, string(body))
	}
	for _, wrong := range []string{"SIZE=private", "SIZE=1.5", "ON=1", "IDS=private", "SIZE="} {
		_, err := BuildInstallConfig(&cobra.Command{}, typedVersion(), InputOptions{SetValues: []string{wrong}}, nil)
		require.ErrorContains(t, err, "expected a JSON")
		require.NotContains(t, err.Error(), "private")
	}
}

func TestConfigFileValuesUseTheTypesOfTheConnectorSchema(t *testing.T) {
	build := func(document string) (*connectivity.ConnectionConfiguration, error) {
		return BuildInstallConfig(&cobra.Command{}, typedVersion(), InputOptions{ConfigFile: "config.yaml"},
			func(*cobra.Command, string) (string, error) { return document, nil })
	}
	config, err := build("env: {SIZE: 1, RATE: \"0.5\", ON: true, IDS: [a], NAME: \"1\"}")
	require.NoError(t, err)
	body, err := json.Marshal(config.Env)
	require.NoError(t, err)
	require.JSONEq(t, `{"SIZE":1,"RATE":0.5,"ON":true,"IDS":["a"],"NAME":"1"}`, string(body))
	for _, document := range []string{"env: {NAME: 1}", "env: {SIZE: true}", "env: {NAME: {secretRef: x}}", "files: {/a: 1}", "files: {/a: {}}"} {
		_, err := build(document)
		require.Error(t, err, document)
	}
}
