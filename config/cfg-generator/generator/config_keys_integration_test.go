package generator_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/internal/testfixture"
	n3iwffactory "github.com/free5gc/n3iwf/pkg/factory"
	nrffactory "github.com/free5gc/nrf/pkg/factory"
	tngffactory "github.com/free5gc/tngf/pkg/factory"
)

// The legacy inputs retain the original YAML scalar text, including leading
// zeros. Only the field names differ from the canonical sample.
func TestConfigKeysLegacyAndCanonical(t *testing.T) {
	nrf := testfixture.NFBlocks(t, "nrf")
	n3iwf := testfixture.NFBlocks(t, "n3iwf")
	tngf := testfixture.NFBlocks(t, "tngf")
	mongo := regexp.MustCompile(`(?m)^([ \t]*)mongodb:[^\n]*\n[ \t]+name:([^\n]*)\n[ \t]+url:([^\n]*)`)
	require.True(t, mongo.MatchString(nrf), "sample must have a nested MongoDB block")
	legacyNRF := mongo.ReplaceAllString(nrf, "${1}MongoDBName:${2}\n${1}MongoDBUrl:${3}")
	legacyN3IWF := strings.ReplaceAll(n3iwf, "plmnId:", "plmnID:")
	legacyTNGF := strings.NewReplacer(
		"plmnId:", "PLMNID:", "mcc:", "MCC:", "mnc:", "MNC:", "sst:", "SST:", "sd:", "SD:",
	).Replace(tngf)
	const globals = `global:
  plmn: {mcc: "001", mnc: "01"}
  mongodb: {name: deployment, url: "mongodb://db.local:27017"}
  snssaiList:
    - {sst: 1, sd: "000001"}
    - {sst: 2, sd: "000002"}
`
	canonical := map[string][]byte{}
	for _, tc := range []struct {
		name, nrf, n3iwf, tngf string
	}{
		{"canonical", nrf, n3iwf, tngf},
		{"legacy", legacyNRF, legacyN3IWF, legacyTNGF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Existing files and new files must both load through the native NFs.
			_, err := nrffactory.ReadConfig(writeFile(t, "nrfcfg.yaml", unwrapNFBlock(tc.nrf)))
			require.NoError(t, err)
			_, err = n3iwffactory.ReadConfig(writeFile(t, "n3iwfcfg.yaml", unwrapNFBlock(tc.n3iwf)))
			require.NoError(t, err)
			_, err = tngffactory.ReadConfig(writeFile(t, "tngfcfg.yaml", unwrapNFBlock(tc.tngf)))
			require.NoError(t, err)

			out := t.TempDir()
			res, err := run(t, writeFile(t, "input.yaml", globals+tc.nrf+tc.n3iwf+tc.tngf), out)
			require.NoError(t, err)
			assert.Equal(t, []string{"nrfcfg.yaml", "n3iwfcfg.yaml", "tngfcfg.yaml"}, res.Files)
			for _, name := range res.Files {
				data, readErr := os.ReadFile(filepath.Join(out, name))
				require.NoError(t, readErr)
				for _, old := range []string{"MongoDBName:", "MongoDBUrl:", "plmnID:", "PLMNID:", "MCC:", "MNC:", "SST:", "SD:"} {
					assert.NotContains(t, string(data), old, name)
				}
				if tc.name == "canonical" {
					canonical[name] = data
				} else {
					assert.Equal(t, string(canonical[name]), string(data), "both spellings must produce the same %s", name)
				}
			}
			nrfOut, err := nrffactory.ReadConfig(filepath.Join(out, "nrfcfg.yaml"))
			require.NoError(t, err)
			assert.Equal(t, "deployment", nrfOut.Configuration.MongoDB.Name)
			assert.Equal(t, "mongodb://db.local:27017", nrfOut.Configuration.MongoDB.Url)
			_, err = n3iwffactory.ReadConfig(filepath.Join(out, "n3iwfcfg.yaml"))
			require.NoError(t, err)
			_, err = tngffactory.ReadConfig(filepath.Join(out, "tngfcfg.yaml"))
			require.NoError(t, err)
		})
	}
}

func unwrapNFBlock(block string) string {
	lines := strings.Split(block, "\n")[1:]
	for i := range lines {
		lines[i] = strings.TrimPrefix(lines[i], "  ")
	}
	return strings.Join(lines, "\n")
}
