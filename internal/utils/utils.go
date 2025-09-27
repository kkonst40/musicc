package utils

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
)

func GetValue(filePath string, fieldKey string) (string, error) {
	// Чтение файла
	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		log.Printf("Ошибка чтения файла %s: %v", filePath, err)
		return "", errors.New("не удалось прочитать файл")
	}

	// Декодирование JSON в map
	var data map[string]interface{}
	err = json.Unmarshal(fileContent, &data)
	if err != nil {
		log.Printf("Ошибка декодирования JSON из файла %s: %v", filePath, err)
		return "", errors.New("некорректный JSON")
	}

	// Получение значения по ключу
	value, ok := data[fieldKey]
	if !ok {
		log.Printf("Ключ '%s' не найден в JSON-файле %s", fieldKey, filePath)
		return "", errors.New("ключ не найден")
	}

	// Проверка типа (ожидаем строку)
	strValue, ok := value.(string)
	if !ok {
		log.Printf("Значение по ключу '%s' не является строкой (файл: %s)", fieldKey, filePath)
		return "", errors.New("значение не строка")
	}

	return strValue, nil
}

func GetCurrentDir() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}

	exeDir := filepath.Dir(exePath)
	return exeDir, nil
}
