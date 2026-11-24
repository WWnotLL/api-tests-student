package favorites

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	advertisementManager "api-tests-template/internal/managers/advertisement"
	"api-tests-template/internal/managers/auth"
	favoritesManager "api-tests-template/internal/managers/favorites"
	base "api-tests-template/tests"
)

// Авторизация основного тестового пользователя.
func login(t *testing.T) (string, string) {
	t.Helper()
	data := auth.Login(
		t,
		os.Getenv("TEST_LOGIN"),
		os.Getenv("TEST_PASSWORD"),
	)
	return data.Token, data.User.Id
}

// авторизует второго тестового пользователя.
func loginSecond(t *testing.T) (string, string) {
	t.Helper()

	require.NotEmpty(t, os.Getenv("TEST_LOGIN_2"), "Не задан TEST_LOGIN_2")
	require.NotEmpty(t, os.Getenv("TEST_PASSWORD_2"), "Не задан TEST_PASSWORD_2")

	data := auth.Login(
		t,
		os.Getenv("TEST_LOGIN_2"),
		os.Getenv("TEST_PASSWORD_2"),
	)

	return data.Token, data.User.Id
}

const (
	testAdPrice         = 1000
	testAdQuantity      = 1
	testPhotoPath       = "../../testdata/думайте.jpg"
	favoriteTitlePrefix = "QA Favorite Test"
	ownTitlePrefix      = "QA Own Ad"
)

// создаёт объявление и возвращает его ID.
func createTestAdvertisementRaw(t *testing.T, token, titlePrefix, description string) string {
	t.Helper()

	_, err := os.Stat(testPhotoPath)
	require.NoError(t, err, "Не найдена фотография: %s", testPhotoPath)

	title := fmt.Sprintf("%s %d", titlePrefix, time.Now().UnixNano())

	body := advertisementManager.CreateAdvertisement(
		t,
		token,
		title,
		description,
		testAdPrice,
		testAdQuantity,
		testPhotoPath,
		http.StatusCreated,
	)

	adID := gjson.Get(body, "id").String()
	require.NotEmpty(t, adID, "Сервер не вернул ID объявления")

	return adID
}

// createTestAdvertisement создаёт объявление с автоматической очисткой.
func createTestAdvertisement(t *testing.T, token, titlePrefix, description string) string {
	t.Helper()

	adID := createTestAdvertisementRaw(t, token, titlePrefix, description)

	t.Cleanup(func() {
		advertisementManager.DeleteAdvertisement(
			t, token, adID, http.StatusNoContent,
		)
	})

	return adID
}

// создание объявления 1 аккаунтом для проверки избранного 2.

func createForeignAdvertisement(t *testing.T) (string, string) {
	t.Helper()

	ownerToken, ownerID := login(t)
	buyerToken, buyerID := loginSecond(t)

	require.NotEqual(t, ownerID, buyerID,
		"Для теста нужны два разных пользователя")

	adID := createTestAdvertisement(
		t,
		ownerToken,
		favoriteTitlePrefix,
		"Тестовое объявление для проверки избранного",
	)

	return buyerToken, adID
}

// Проверяем наличие конкретного объявления в избранном.
func containsFavorite(body, adID string) bool {
	for _, item := range gjson.Get(body, "items").Array() {
		if item.Get("advertisement.id").String() == adID {
			return true
		}
	}
	return false
}

// Добавляем объявление и заранее регистрируем очистку.
func addWithCleanup(
	t *testing.T,
	token, adID string,
) (string, func()) {
	t.Helper()

	status, body := favoritesManager.AddFavorite(t, token, adID)

	active := status == http.StatusCreated

	if active {
		t.Cleanup(func() {
			if !active {
				return
			}

			cleanupStatus, cleanupBody := favoritesManager.DeleteFavorite(
				t, token, adID,
			)

			require.Truef(
				t,
				cleanupStatus == http.StatusNoContent ||
					cleanupStatus == http.StatusNotFound,
				"Ошибка очистки избранного: %d %s",
				cleanupStatus,
				cleanupBody,
			)
		})
	}

	require.Equalf(
		t,
		http.StatusCreated,
		status,
		"Ошибка добавления в избранное: %s",
		body,
	)

	return body, func() { active = false }
}

// Генерируем корректно сформированный UUID для несуществующего объекта.
func missingAdvertisementID(t *testing.T) string {
	t.Helper()

	var b [16]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err)

	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16],
	)
}

// Позитивный сценарий: добавить → увидеть → удалить → не увидеть.
func TestFavoritesFullCycle(t *testing.T) {
	base.SetupSuite()
	token, adID := createForeignAdvertisement(t)

	t.Log("Шаг 1: добавление объявления в избранное")
	body, markRemoved := addWithCleanup(t, token, adID)

	require.NotEmpty(t, gjson.Get(body, "favorite_id").String())
	require.NotEmpty(t, gjson.Get(body, "added_at").String())
	require.Equal(t, adID, gjson.Get(body, "advertisement.id").String())

	t.Log("Шаг 2: проверка списка избранного")
	status, listBody := favoritesManager.ListFavorites(t, token)
	require.Equalf(t, http.StatusOK, status, "%s", listBody)
	require.True(t, containsFavorite(listBody, adID))

	t.Log("Шаг 3: удаление из избранного")
	status, deleteBody := favoritesManager.DeleteFavorite(t, token, adID)
	require.Equalf(t, http.StatusNoContent, status, "%s", deleteBody)
	markRemoved()

	t.Log("Шаг 4: проверка отсутствия объявления")
	status, listBody = favoritesManager.ListFavorites(t, token)
	require.Equalf(t, http.StatusOK, status, "%s", listBody)
	require.False(t, containsFavorite(listBody, adID))
}

// Повторное добавление должно возвращать конфликт.
func TestFavoritesDuplicate(t *testing.T) {
	base.SetupSuite()
	token, adID := createForeignAdvertisement(t)

	_, _ = addWithCleanup(t, token, adID)

	status, body := favoritesManager.AddFavorite(t, token, adID)

	require.Equalf(t, http.StatusConflict, status, "%s", body)
	require.NotEmpty(t, gjson.Get(body, "error").String())
}

// Собственное объявление нельзя добавлять в избранное.

func TestFavoritesCannotAddOwnAdvertisement(t *testing.T) {
	base.SetupSuite()
	token, _ := login(t)

	adID := createTestAdvertisement(
		t,
		token,
		ownTitlePrefix,
		"Проверка запрета на добавление собственного объявления",
	)

	status, body := favoritesManager.AddFavorite(t, token, adID)

	require.Equalf(t, http.StatusForbidden, status, "%s", body)
	require.NotEmpty(t, gjson.Get(body, "error").String())
}

// Несуществующее объявление нельзя добавить или удалить.
func TestFavoritesNonexistentAdvertisement(t *testing.T) {
	base.SetupSuite()
	token, _ := login(t)
	adID := missingAdvertisementID(t)

	t.Run("add", func(t *testing.T) {
		status, body := favoritesManager.AddFavorite(t, token, adID)
		require.Equalf(t, http.StatusNotFound, status, "%s", body)
		require.Equal(t, "not_found", gjson.Get(body, "error").String(), "Неверный тип ошибки при добавлении")
		require.Equal(t, "Advertisement not found", gjson.Get(body, "message").String(), "Неверное сообщение при добавлении")
	})

	t.Run("delete", func(t *testing.T) {
		status, body := favoritesManager.DeleteFavorite(t, token, adID)
		require.Equalf(t, http.StatusNotFound, status, "%s", body)
		require.Equal(t, "not_found", gjson.Get(body, "error").String(), "Неверный тип ошибки при удалении")
		require.Equal(t, "Favorite entry not found", gjson.Get(body, "message").String(), "Неверное сообщение при удалении")
	})
}

// Все три операции должны отклоняться без авторизации.
func TestFavoritesWithoutAuthorization(t *testing.T) {
	base.SetupSuite()
	adID := missingAdvertisementID(t)

	t.Run("list", func(t *testing.T) {
		status, body := favoritesManager.ListFavorites(t, "")
		require.Equalf(t, http.StatusUnauthorized, status, "%s", body)
	})

	t.Run("add", func(t *testing.T) {
		status, body := favoritesManager.AddFavorite(t, "", adID)
		require.Equalf(t, http.StatusUnauthorized, status, "%s", body)
	})

	t.Run("delete", func(t *testing.T) {
		status, body := favoritesManager.DeleteFavorite(t, "", adID)
		require.Equalf(t, http.StatusUnauthorized, status, "%s", body)
	})
}
