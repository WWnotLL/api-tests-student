package advertisement

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/tidwall/gjson"

	advertisementManager "api-tests-template/internal/managers/advertisement"
	advertisementsManager "api-tests-template/internal/managers/advertisements"
	"api-tests-template/internal/managers/auth"
	"api-tests-template/internal/managers/auth/models"
	base "api-tests-template/tests"
)

const (
	testAdvertisementPrice    = 15000
	testAdvertisementQuantity = 2
	testAdvertisementPhoto    = "думайте.jpg"
)

type CreateAdvertisementSuite struct {
	suite.Suite
	loginData models.LoginOkResponse
}

// createdAdvertisementData хранит данные созданного объявления.
type createdAdvertisementData struct {
	id          string
	title       string
	description string
	price       int
	quantity    int
	createBody  string
}

func TestCreateAdvertisementSuite(t *testing.T) {
	suite.Run(t, new(CreateAdvertisementSuite))
}

func (s *CreateAdvertisementSuite) SetupSuite() {
	base.SetupSuite()

	base.Precondition("Авторизация тестового пользователя")

	s.loginData = auth.Login(
		s.T(),
		os.Getenv("TEST_LOGIN"),
		os.Getenv("TEST_PASSWORD"),
	)
}

// Основной позитивный сценарий создания объявления.
func (s *CreateAdvertisementSuite) TestCreateWithAllFields() {
	ad := s.createAdvertisementForTest()

	s.checkCreateResponse(ad)
	s.checkAdvertisementByID(ad)
	s.checkAdvertisementInSearch(ad)
	s.checkAdvertisementPhotos(ad)
}

// createAdvertisementForTest создаёт объявление и регистрирует очистку.
func (s *CreateAdvertisementSuite) createAdvertisementForTest() createdAdvertisementData {
	t := s.T()

	ad := createdAdvertisementData{
		title:       fmt.Sprintf("QA API Test %d", time.Now().UnixNano()),
		description: "Тестовое объявление для проверки API",
		price:       testAdvertisementPrice,
		quantity:    testAdvertisementQuantity,
	}

	photoPath := filepath.Join(
		"..", "..", "testdata", testAdvertisementPhoto,
	)

	t.Log("Шаг 1: создание объявления со всеми полями")

	ad.createBody = advertisementManager.CreateAdvertisement(
		t,
		s.loginData.Token,
		ad.title,
		ad.description,
		ad.price,
		ad.quantity,
		photoPath,
		http.StatusCreated,
	)

	ad.id = gjson.Get(ad.createBody, "id").String()
	require.NotEmpty(t, ad.id, "ID созданного объявления отсутствует")

	t.Cleanup(func() {
		t.Logf("Очистка: удаляем тестовое объявление %s", ad.id)

		advertisementManager.DeleteAdvertisement(
			t,
			s.loginData.Token,
			ad.id,
			http.StatusNoContent,
		)
	})

	return ad
}

// checkCreateResponse проверяет поля ответа POST /advertisement.
func (s *CreateAdvertisementSuite) checkCreateResponse(ad createdAdvertisementData) {
	t := s.T()
	t.Log("Шаг 2: проверка ответа на создание")

	require.Equal(t, ad.title,
		gjson.Get(ad.createBody, "title").String(),
		"Название в ответе POST не совпадает")

	require.Equal(t, ad.description,
		gjson.Get(ad.createBody, "description").String(),
		"Описание в ответе POST не совпадает")

	require.Equal(t, int64(ad.price),
		gjson.Get(ad.createBody, "price").Int(),
		"Цена в ответе POST не совпадает")

	require.Equal(t, int64(ad.quantity),
		gjson.Get(ad.createBody, "quantity").Int(),
		"Количество в ответе POST не совпадает")

	require.Len(t,
		gjson.Get(ad.createBody, "photos").Array(),
		1,
		"Ожидалась одна фотография в ответе POST")

	t.Logf("Объявление создано: %s", ad.id)
}

// checkAdvertisementByID проверяет сохранённое объявление через GET.
func (s *CreateAdvertisementSuite) checkAdvertisementByID(ad createdAdvertisementData) {
	t := s.T()
	t.Log("Шаг 3: получение объявления по ID")

	body := advertisementManager.GetAdvertisement(
		t,
		ad.id,
		http.StatusOK,
	)

	require.Equal(t, ad.id,
		gjson.Get(body, "id").String(),
		"ID полученного объявления не совпадает")

	require.Equal(t, ad.title,
		gjson.Get(body, "title").String(),
		"Название объявления не совпадает")

	require.Equal(t, ad.description,
		gjson.Get(body, "description").String(),
		"Описание объявления не совпадает")

	require.Equal(t, int64(ad.price),
		gjson.Get(body, "price").Int(),
		"Цена объявления не совпадает")

	require.Equal(t, int64(ad.quantity),
		gjson.Get(body, "quantity").Int(),
		"Количество товара не совпадает")

	require.Equal(t, s.loginData.User.Id,
		gjson.Get(body, "user_id").String(),
		"Объявление принадлежит другому пользователю")

	require.Len(t,
		gjson.Get(body, "photos").Array(),
		1,
		"Количество фотографий не совпадает")

	require.NotEmpty(t,
		gjson.Get(body, "photos.0.url").String(),
		"URL фотографии отсутствует")
}

// checkAdvertisementInSearch проверяет поиск по точному названию.
func (s *CreateAdvertisementSuite) checkAdvertisementInSearch(ad createdAdvertisementData) {
	t := s.T()
	t.Log("Шаг 4: поиск объявления по полному названию")

	body := advertisementsManager.SearchAdvertisements(
		t,
		ad.title,
		http.StatusOK,
	)

	items := gjson.Get(body, "items").Array()
	found := false

	for _, item := range items {
		if item.Get("id").String() == ad.id {
			require.Equal(t, ad.title,
				item.Get("title").String(),
				"Название найденного объявления не совпадает")
			found = true
			break
		}
	}

	require.Truef(t, found,
		"Созданное объявление с ID %s не найдено в поиске: %s",
		ad.id, body)
}

// checkAdvertisementPhotos проверяет фотографии через отдельный GET.
func (s *CreateAdvertisementSuite) checkAdvertisementPhotos(ad createdAdvertisementData) {
	t := s.T()
	t.Log("Шаг 5: получение и проверка фотографий")

	body := advertisementsManager.GetAdvertisementPhotos(
		t,
		s.loginData.Token,
		ad.id,
		http.StatusOK,
	)

	photos := gjson.Parse(body).Array()

	require.Len(t, photos, 1,
		"Ожидалась одна фотография в ответе GET")

	require.NotEmpty(t,
		photos[0].Get("id").String(),
		"ID фотографии отсутствует")

	require.NotEmpty(t,
		photos[0].Get("url").String(),
		"URL фотографии отсутствует")

	require.Equal(t,
		gjson.Get(ad.createBody, "photos.0.id").String(),
		photos[0].Get("id").String(),
		"ID фотографии не совпадает с ответом POST")

	require.Equal(t,
		gjson.Get(ad.createBody, "photos.0.url").String(),
		photos[0].Get("url").String(),
		"URL фотографии не совпадает с ответом POST")
}
