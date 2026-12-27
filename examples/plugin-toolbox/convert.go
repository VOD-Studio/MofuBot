package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

type dimension uint8

const (
	length dimension = iota
	mass
	volume
	duration
	temperature
)

const (
	celsius    = "°C"
	fahrenheit = "°F"
	kelvin     = "K"
)

type unit struct {
	name      string
	dimension dimension
	factor    float64 // 比例单位换成米、克、升或秒的倍率
}

var errConvertSyntax = errors.New("请按“数值 原单位 目标单位”填写，例如 /convert 5 km m 或 /convert 32°F to °C")

var units = func() map[string]unit {
	units := make(map[string]unit)
	add := func(kind dimension, name string, factor float64, aliases string) {
		u := unit{name: name, dimension: kind, factor: factor}
		units[strings.ToLower(name)] = u
		for _, alias := range strings.Fields(aliases) {
			units[alias] = u
		}
	}
	add(length, "km", 1000, "千米 公里")
	add(length, "m", 1, "米")
	add(length, "cm", 0.01, "厘米 公分")
	add(length, "mm", 0.001, "毫米")
	add(length, "μm", 1e-6, "µm um 微米")
	add(length, "in", 0.0254, "inch inches 英寸")
	add(length, "ft", 0.3048, "foot feet 英尺")
	add(length, "yd", 0.9144, "码")
	add(length, "mi", 1609.344, "mile miles 英里")
	add(mass, "mg", 0.001, "毫克")
	add(mass, "g", 1, "克")
	add(mass, "kg", 1000, "千克 公斤")
	add(mass, "t", 1e6, "吨")
	add(mass, "市斤", 500, "斤")
	add(mass, "lb", 453.59237, "lbs 磅")
	add(mass, "oz", 28.349523125, "盎司")
	add(volume, "mL", 0.001, "毫升")
	add(volume, "L", 1, "升")
	add(volume, "m³", 1000, "m3 立方米")
	add(duration, "ms", 0.001, "毫秒")
	add(duration, "s", 1, "sec 秒")
	add(duration, "min", 60, "分钟 分")
	add(duration, "h", 3600, "hr 小时")
	add(duration, "d", 86400, "day days 天 日")
	add(temperature, celsius, 0, "c ℃ 摄氏 摄氏度")
	add(temperature, fahrenheit, 0, "f ℉ 华氏 华氏度")
	add(temperature, kelvin, 0, "开尔文")
	return units
}()

func convertCommand(_ context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
	if len(args) > 256 {
		return plugin.Result{}, errors.New("换算参数太长了")
	}
	args = strings.TrimSpace(args)
	end := decimalEnd(args)
	if end == 0 {
		return plugin.Result{}, errConvertSyntax
	}
	fields := strings.Fields(args[end:])
	switch len(fields) {
	case 2:
		return convert(args[:end], fields[0], fields[1])
	case 3:
		switch strings.ToLower(fields[1]) {
		case "to", "到", "转", "换成", "->":
			return convert(args[:end], fields[0], fields[2])
		}
	}
	return plugin.Result{}, errConvertSyntax
}

func convertTool(_ context.Context, raw json.RawMessage, _ plugin.Scope) (plugin.Result, error) {
	var input struct {
		Value    json.Number
		From, To string
	}
	if err := decodeToolArguments(raw, &input); err != nil {
		return plugin.Result{}, err
	}
	return convert(string(input.Value), input.From, input.To)
}

func convert(number, fromName, toName string) (plugin.Result, error) {
	if len(number) > 64 || len(fromName) > 32 || len(toName) > 32 {
		return plugin.Result{}, errors.New("换算参数太长了")
	}
	if number == "" {
		return plugin.Result{}, errors.New("请填写要换算的数值")
	}
	value, err := parseNumber(number)
	if err != nil {
		return plugin.Result{}, err
	}
	from, fromOK := units[strings.ToLower(strings.TrimSpace(fromName))]
	to, toOK := units[strings.ToLower(strings.TrimSpace(toName))]
	if !fromOK || !toOK {
		return plugin.Result{}, errors.New("不认识这个单位；支持常见的长度、质量、温度、容量和时间单位，如 cm、kg、°C、mL、min")
	}
	if from.dimension != to.dimension {
		return plugin.Result{}, errors.New("只能在同一类单位之间换算")
	}

	var result float64
	if from.dimension == temperature {
		result, err = convertTemperature(value, from.name, to.name)
		if err != nil {
			return plugin.Result{}, err
		}
	} else {
		result = value * (from.factor / to.factor)
	}
	if !finite(result) {
		return plugin.Result{}, errNonFinite
	}
	return plugin.Result{Text: formatNumber(value) + " " + from.name + " = " + formatNumber(result) + " " + to.name}, nil
}

func convertTemperature(value float64, from, to string) (float64, error) {
	if (from == celsius && value < -273.15) || (from == fahrenheit && value < -459.67) || (from == kelvin && value < 0) {
		return 0, errors.New("温度不能低于绝对零度")
	}
	if from == to {
		return value, nil
	}
	switch from {
	case celsius:
		if to == kelvin {
			return value + 273.15, nil
		}
		return value*(9.0/5) + 32, nil
	case fahrenheit:
		if to == kelvin {
			return (value + 459.67) * (5.0 / 9), nil
		}
		return (value - 32) * (5.0 / 9), nil
	default: // 开尔文
		if to == celsius {
			return value - 273.15, nil
		}
		return (value-273.15)*(9.0/5) + 32, nil
	}
}
