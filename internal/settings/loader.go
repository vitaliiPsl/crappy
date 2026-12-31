package settings

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/go-playground/validator/v10"
	"gopkg.in/yaml.v3"

	"github.com/vitaliipsl/crappy/internal/tools"
	"github.com/vitaliipsl/crappy/internal/utils"
)

var validatorInstance = newValidator()

func Path() (string, error) {
	return utils.ResolvePath(cmp.Or(os.Getenv(EnvPath), DefaultPath))
}

func Load() (Settings, error) {
	path, err := Path()
	if err != nil {
		return Settings{}, err
	}

	return LoadFile(path)
}

func LoadFile(path string) (Settings, error) {
	path, err := utils.ResolvePath(path)
	if err != nil {
		return Settings{}, fmt.Errorf("resolve settings path: %w", err)
	}

	value, err := loadFile(path)
	if err == nil {
		return value, nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return Settings{}, err
	}

	data, err := yaml.Marshal(defaults())
	if err != nil {
		return Settings{}, fmt.Errorf("encode default settings: %w", err)
	}

	if err := utils.SeedFile(path, data); err != nil {
		return Settings{}, fmt.Errorf("seed settings: %w", err)
	}

	return loadFile(path)
}

func loadFile(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}

	value := defaults()
	if err := decode(data, &value); err != nil {
		return Settings{}, fmt.Errorf("decode settings: %w", err)
	}

	if err := validatorInstance.Struct(value); err != nil {
		return Settings{}, fmt.Errorf("validate settings: %w", err)
	}

	value.ConfigPath, err = utils.ResolvePathFromFile(path, value.ConfigPath)
	if err != nil {
		return Settings{}, fmt.Errorf("resolve config path: %w", err)
	}

	value.SessionsPath, err = utils.ResolvePathFromFile(path, value.SessionsPath)
	if err != nil {
		return Settings{}, fmt.Errorf("resolve sessions path: %w", err)
	}

	value.Memory.Path, err = utils.ResolvePathFromFile(path, value.Memory.Path)
	if err != nil {
		return Settings{}, fmt.Errorf("resolve memory path: %w", err)
	}

	value.CredentialsPath, err = utils.ResolvePathFromFile(path, value.CredentialsPath)
	if err != nil {
		return Settings{}, fmt.Errorf("resolve provider credentials path: %w", err)
	}

	value.MCP.CredentialsPath, err = utils.ResolvePathFromFile(path, value.MCP.CredentialsPath)
	if err != nil {
		return Settings{}, fmt.Errorf("resolve MCP credentials path: %w", err)
	}

	return value, nil
}

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())

	err := v.RegisterValidation("toolname", func(field validator.FieldLevel) bool {
		return tools.ValidName(field.Field().String())
	})
	if err != nil {
		panic(err)
	}

	return v
}

func decode(data []byte, value any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	if err := decoder.Decode(value); err != nil {
		return err
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple YAML documents are not supported")
		}

		return err
	}

	return nil
}
