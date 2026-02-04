package utils

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func LoadConfigurationFile(configPath string) (map[string]string, error) {
	if len(configPath) <= 0 {
		return nil, errors.New("the address of the configuration file cannot be empty")
	}

	file, err := os.Open(configPath)
	defer file.Close()

	if err != nil {
		return nil, errors.New(fmt.Sprintf("conf file read error, conf path [%v], err: %v", configPath, err))
	}

	reader := bufio.NewReader(file)
	configMap := make(map[string]string)

	for {
		line, _, err := reader.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New(fmt.Sprintf("conf file read error, conf path [%v], err: %v", configPath, err))
		}
		lineStr := string(line)
		if len(lineStr) > 0 && len(strings.Split(lineStr, "=")) == 2 {
			lineStrSplit := strings.Split(lineStr, "=")
			configMap[lineStrSplit[0]] = lineStrSplit[1]
		}
	}
	return configMap, nil
}
