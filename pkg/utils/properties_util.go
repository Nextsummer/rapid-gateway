package utils

import (
	"reflect"
	"strconv"
	"strings"
)

func Properties2Object(m map[string]string, object any, prefix string) {
	refT := reflect.TypeOf(object)

	for i := 0; i < refT.NumMethod(); i++ {
		methodT := refT.Method(i)
		methodName := methodT.Name
		if !strings.HasPrefix(methodName, "Set") {
			continue
		}
		methodV := reflect.ValueOf(object).MethodByName(methodName)
		property := m[prefix+strings.ToLower(methodName[3:4])+methodName[4:]]
		parameterTypes := methodT.Type.In(1).String()

		if len(property) == 0 || len(parameterTypes) == 0 {
			continue
		}

		var value any
		switch parameterTypes {
		case "int":
			value, _ = strconv.Atoi(property)
		case "int32":
			tmp, _ := strconv.ParseInt(property, 10, 32)
			value = int32(tmp)
		case "int64":
			value, _ = strconv.ParseInt(property, 10, 64)
		case "double":
			value, _ = strconv.ParseBool(property)
		case "float32":
			tmp, _ := strconv.ParseFloat(property, 32)
			value = float32(tmp)
		case "float64":
			value, _ = strconv.ParseFloat(property, 64)
		case "string":
			value = property
		case "bool":
			value, _ = strconv.ParseBool(property)
		default:
			continue
		}
		args := []reflect.Value{reflect.ValueOf(value)}
		methodV.Call(args)
	}
}
