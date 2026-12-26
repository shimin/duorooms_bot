package internal

import (
	"errors"

	"gopkg.in/yaml.v3"

	"gitlab.com/tehidev/go/monolog"
)

type Config struct {
	GitHash   string `yaml:"-"`
	BuildDate string `yaml:"-"`

	Logger LoggerConfig `yaml:"log"`

	Postgres PostgresConfig `yaml:"postgres"`

	Redis RedisConfig `yaml:"redis"`

	Media MediaConfig `yaml:"media"`

	Web WebConfig `yaml:"web"`

	Bot BotConfig `yaml:"bot"`
}

type LoggerConfig struct {
	Level    monolog.Level `yaml:"level"`
	Stdout   bool          `yaml:"stdout"`
	File     bool          `yaml:"file"`
	Filename string        `yaml:"filename"`
}

type PostgresConfig struct {
	Database string `yaml:"database"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Address  string `yaml:"address"`
}

type RedisConfig struct {
	Address  string `yaml:"address"`
	Password string `yaml:"password"`
}

type MediaConfig struct {
	DIR string `yaml:"dir"`
	URL string `yaml:"url"`
}

type WebConfig struct {
	Host          string `yaml:"host"`
	AdminPassword string `yaml:"admin_password"`
	HTTPPort      uint16 `yaml:"http_port"`
}

type BotConfig struct {
	AccessToken string `yaml:"access_token"`
}

func LoadConfig(gitHash, buildDate, configFile string) (*Config, error) {
	conf := &Config{Web: WebConfig{Host: "127.0.0.1"}}

	if configFile == "" {
		return nil, errors.New("config file not found")
	}

	if err := yaml.Unmarshal([]byte(configFile), &conf); err != nil {
		return nil, err
	}

	conf.GitHash = gitHash
	conf.BuildDate = buildDate

	return conf, nil
}
