package favorites

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	advertisementManager "api-tests-template/internal/managers/advertisement"
	favoritesManager "api-tests-template/internal/managers/favorites"
	base "api-tests-template/tests"
)

func TestFavoriteDisappearsAfterAdvertisementDeletion(t *testing.T) {
	base.SetupSuite()

	ownerToken, ownerID := login(t)
	buyerToken, buyerID := loginSecond(t)

	require.NotEqual(t, ownerID, buyerID, "Для каскадного теста нужны два разных пользователя")

	t.Log("Шаг 1: первый пользователь создаёт объявление")

	adID := createTestAdvertisementRaw(
		t,
		ownerToken,
		"QA Favorite Cascade",
		"Проверка удаления объявления из избранного",
	)

	deleted := false

	t.Cleanup(func() {
		if !deleted {
			advertisementManager.DeleteAdvertisement(
				t, ownerToken, adID, http.StatusNoContent,
			)
		}
	})

	t.Log("Шаг 2: второй пользователь добавляет объявление в избранное")

	_, _ = addWithCleanup(t, buyerToken, adID)

	status, listBody := favoritesManager.ListFavorites(t, buyerToken)
	require.Equalf(t, http.StatusOK, status, "%s", listBody)
	require.True(t, containsFavorite(listBody, adID))

	t.Log("Шаг 3: владелец удаляет объявление")

	advertisementManager.DeleteAdvertisement(
		t,
		ownerToken,
		adID,
		http.StatusNoContent,
	)
	deleted = true

	t.Log("Шаг 4: проверяем исчезновение из избранного")

	// Несколько попыток на случай небольшой задержки обновления.
	var lastBody string
	for attempt := 0; attempt < 5; attempt++ {
		status, lastBody = favoritesManager.ListFavorites(t, buyerToken)
		require.Equalf(t, http.StatusOK, status, "%s", lastBody)

		if !containsFavorite(lastBody, adID) {
			return
		}

		time.Sleep(200 * time.Millisecond)
	}

	t.Fatalf(
		"Удалённое объявление %s осталось в избранном: %s",
		adID,
		lastBody,
	)
}
