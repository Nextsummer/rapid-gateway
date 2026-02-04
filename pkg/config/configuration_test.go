package config

import (
	"fmt"
	"github.com/Nextsummer/rapid-gateway/pkg/utils"
	"os"
	"testing"
)

func TestProperties2Object(t *testing.T) {
	r := RapidConfig{}
	configMap, _ := utils.LoadConfigurationFile("C:\\Users\\Administrator\\go\\src\\github.com\\Nextsummer\\rapid-gateway\\conf\\rapid.properties")

	utils.Properties2Object(configMap, &r, "")

	fmt.Println(r.Port, r.HttpPort, r.HttpBackendURL)

	fmt.Println(os.Getenv("GOVERSION"))
}
