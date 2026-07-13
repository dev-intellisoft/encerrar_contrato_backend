package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"ec.com/auth"
	"ec.com/database"
	m "ec.com/models"
	"ec.com/pkg/websocket"
	"ec.com/routes"
	s "ec.com/storage"
	"github.com/go-oauth2/oauth2/v4/errors"
	"github.com/go-oauth2/oauth2/v4/generates"
	"github.com/go-oauth2/oauth2/v4/manage"
	"github.com/go-oauth2/oauth2/v4/models"
	"github.com/go-oauth2/oauth2/v4/server"
	"github.com/go-oauth2/oauth2/v4/store"
	"github.com/gofiber/contrib/socketio"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	jwtware "github.com/gofiber/jwt/v3"
	"github.com/golang-jwt/jwt"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/valyala/fasthttp/fasthttpadaptor"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Println("Configuration file not found, using environment defaults")
	}
	//pkg.InitNode()
	database.Connect()
	websocket.InitSocket()
}

func jwtError(c *fiber.Ctx, err error) error {
	println(err.Error())
	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
		"error": "Unauthorized",
	})
}

func resolveStaticDir(name string, candidates ...string) string {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}

		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			absolutePath, absErr := filepath.Abs(candidate)
			if absErr == nil {
				log.Printf("Static %s served from %s", name, absolutePath)
				return absolutePath
			}

			log.Printf("Static %s served from %s", name, candidate)
			return candidate
		}
	}

	fallback := candidates[len(candidates)-1]
	log.Printf("Static %s fallback path not found, using %s", name, fallback)
	return fallback
}

func main() {
	manager := manage.NewDefaultManager()
	manager.SetAuthorizeCodeTokenCfg(manage.DefaultAuthorizeCodeTokenCfg)
	manager.MustTokenStorage(s.NewFileTokenStore("oauth_tokens.db"))
	srv := server.NewDefaultServer(manager)
	clientStore := store.NewClientStore()
	manager.MapClientStorage(clientStore)
	manager.MapAccessGenerate(
		generates.NewJWTAccessGenerate("auth-server", []byte("SECRET_SIGNING_KEY"), jwt.SigningMethodHS256),
	)

	clientStore.Set("encerrar", &models.Client{
		ID:     "encerrar",
		Secret: "contract123",
		Domain: "http://localhost",
	})

	manager.SetRefreshTokenCfg(manage.DefaultRefreshTokenCfg)

	srv.SetPasswordAuthorizationHandler(func(ctx context.Context, clientID, username, password string) (string, error) {
		log.Printf("PasswordAuthHandler: client=%s user=%s pass=%s", clientID, username, password)

		var user m.User
		var err error

		if len(password) == 4 {
			log.Println("Trying validation code login")
			user, err = auth.GetUserWithValidaCode(username, password)
		} else {
			log.Println("Trying password login")
			user, err = auth.GetUserWithPassword(username, password)
		}

		if err != nil {
			log.Println("Auth failed:", err)
			return "", errors.ErrAccessDenied
		}

		userJSON, _ := json.Marshal(struct {
			ID     uuid.UUID
			Agency string
			Email  string
			Avatar string
		}{
			ID:     user.ID,
			Agency: user.Agency,
			Email:  user.Email,
			Avatar: user.Avatar,
		})

		log.Println("Auth success:", string(userJSON))
		return string(userJSON), nil
	})

	app := fiber.New()
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*", // or "http://localhost:58499"
		AllowMethods: "GET,POST,PUT,DELETE,OPTIONS",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
	}))
	routes.RegistrationRoutes(app)
	routes.PaymentRoutes(app)

	publicDir := resolveStaticDir("public", os.Getenv("PUBLIC_DIR"), "./public", "../public", "/root/public")
	uploadsDir := resolveStaticDir("uploads", os.Getenv("UPLOADS_DIR"), "./uploads", "../uploads", "/root/uploads")
	agencyStorageDir := resolveStaticDir("agency-storage", os.Getenv("AGENCY_STORAGE_DIR"), "./storage/agencies", "../storage/agencies", "/root/storage/agencies")

	app.Static("/", publicDir)
	app.Static("/angecies", filepath.Join(uploadsDir, "angecies"))
	app.Static("/storage/agencies", agencyStorageDir)

	app.Post("/token", func(c *fiber.Ctx) error {
		fasthttpadaptor.NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			err := srv.HandleTokenRequest(w, r)
			if err != nil {
				println(err.Error())
				http.Error(w, err.Error(), http.StatusBadRequest)
			}
		}))(c.Context())

		return nil
	})

	app.Get("/ws/:id", socketio.New(websocket.WebSocketHandler))

	app.Post("/validation/code", func(c *fiber.Ctx) error {
		fasthttpadaptor.NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := srv.HandleTokenRequest(w, r)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
			}
		}))(c.Context())

		return nil
	})

	app.Use("/", jwtware.New(jwtware.Config{
		SigningKey:   []byte("SECRET_SIGNING_KEY"),
		ContextKey:   "user", // onde o token será armazenado no contexto
		ErrorHandler: jwtError,
	}))

	routes.UserRoutes(app)
	routes.SolicitationRoutes(app)
	routes.AgencyRoutes(app)
	routes.ServiceRoutes(app)

	app.Static("/documents", uploadsDir, fiber.Static{
		Browse: true,
	})

	port := os.Getenv("PORT")

	if err := app.Listen(":" + port); err != nil {
		println(err.Error())
	}
}
