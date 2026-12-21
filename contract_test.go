package pdrest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	contractRevision = "2026-09-17"
	contractPrefix   = "/v1/pdapi"
	contractToken    = "contract-token"
	contractPlayer   = "steam_76561198012345678"
	contractGuildID  = "f0a1c3e9-7d5b-4a28-8c33-411fdc2e6b74"
	contractBaseID   = "13b9e8d7-4f2c-42a1-b79e-fc2a9186e4d5"
	contractIP       = "203.0.113.7"
)

type contractEndpoint struct {
	name         string
	method       string
	path         string
	query        string
	requestBody  string
	responseBody string
	invoke       func(*Client) (any, error)
	verify       func(*testing.T, any)
}

func TestDocumentedRESTContract_Success(t *testing.T) {
	for _, endpoint := range documentedContractEndpoints(t) {
		t.Run(endpoint.name, func(t *testing.T) {
			server := newContractServer(t, endpoint)
			defer server.Close()

			client, err := NewClient(server.URL, contractToken)
			if err != nil {
				t.Fatalf("NewClient failed: %v", err)
			}
			result, err := endpoint.invoke(client)
			if err != nil {
				t.Fatalf("endpoint failed: %v", err)
			}
			if endpoint.verify == nil {
				t.Fatalf("missing contract verifier for %s", endpoint.name)
			}
			endpoint.verify(t, result)
		})
	}
}

func TestDocumentedRESTContract_Errors(t *testing.T) {
	for _, endpoint := range documentedContractEndpoints(t) {
		t.Run(endpoint.name, func(t *testing.T) {
			server := newContractErrorServer(t, endpoint, http.StatusBadRequest)
			defer server.Close()

			client, err := NewClient(server.URL, contractToken)
			if err != nil {
				t.Fatalf("NewClient failed: %v", err)
			}
			_, err = endpoint.invoke(client)
			apiErr := assertAPIError(t, err, http.StatusBadRequest)
			wantPath := endpoint.path
			if endpoint.query != "" {
				wantPath += "?" + endpoint.query
			}
			if apiErr.Method != endpoint.method || apiErr.Path != wantPath {
				t.Fatalf("unexpected request metadata: got %s %s, want %s %s",
					apiErr.Method, apiErr.Path, endpoint.method, wantPath)
			}
		})
	}
}

func TestAPIErrorStatuses(t *testing.T) {
	statuses := []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusInternalServerError,
	}
	methods := []struct {
		name   string
		invoke func(*Client) error
	}{
		{
			name: "GET",
			invoke: func(client *Client) error {
				_, err := client.GetVersion(context.Background())
				return err
			},
		},
		{
			name: "POST",
			invoke: func(client *Client) error {
				_, err := client.ReloadConfig(context.Background())
				return err
			},
		},
	}
	for _, method := range methods {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s/%d", method.name, status), func(t *testing.T) {
				assertAPIErrorStatus(t, status, method.invoke)
			})
		}
	}
}

func assertAPIErrorStatus(t *testing.T, status int, invoke func(*Client) error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeContractError(w, status)
	}))
	defer server.Close()

	client, err := NewClient(server.URL, contractToken)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	_ = assertAPIError(t, invoke(client), status)
}

func assertAPIError(t *testing.T, err error, status int) *APIError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected status %d error", status)
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != status {
		t.Fatalf("unexpected status: got %d, want %d", apiErr.StatusCode, status)
	}
	if apiErr.Envelope == nil || apiErr.Envelope.Error.Code != "ERROR_CODE" ||
		apiErr.Envelope.Error.Message != "request failed" {
		t.Fatalf("expected documented error envelope, got %+v", apiErr.Envelope)
	}
	return apiErr
}

func documentedContractEndpoints(t *testing.T) []contractEndpoint {
	t.Helper()

	postResponses := readContractResponses(t)

	return []contractEndpoint{
		{
			name:         "version",
			verify:       verifyVersion,
			method:       http.MethodGet,
			path:         "/version",
			responseBody: readContractFixture(t, "version.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetVersion(context.Background())
			},
		},
		{
			name:         "guilds",
			verify:       verifyGuilds,
			method:       http.MethodGet,
			path:         "/guilds",
			responseBody: readContractFixture(t, "guilds.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetGuilds(context.Background())
			},
		},
		{
			name:         "guild",
			verify:       verifyGuild,
			method:       http.MethodGet,
			path:         "/guild/" + contractGuildID,
			responseBody: readContractFixture(t, "guild.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetGuild(context.Background(), contractGuildID)
			},
		},
		{
			name:         "players",
			verify:       verifyPlayers,
			method:       http.MethodGet,
			path:         "/players",
			responseBody: readContractFixture(t, "players.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetPlayers(context.Background())
			},
		},
		{
			name:         "player",
			verify:       verifyPlayer,
			method:       http.MethodGet,
			path:         "/player/" + contractPlayer,
			responseBody: readContractFixture(t, "player.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetPlayer(context.Background(), contractPlayer)
			},
		},
		{
			name:         "pals",
			verify:       verifyPals,
			method:       http.MethodGet,
			path:         "/pals/" + contractPlayer,
			responseBody: readContractFixture(t, "pals.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetPals(context.Background(), contractPlayer)
			},
		},
		{
			name:         "items",
			verify:       verifyItems,
			method:       http.MethodGet,
			path:         "/items/" + contractPlayer,
			responseBody: readContractFixture(t, "items.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetItems(context.Background(), contractPlayer)
			},
		},
		{
			name:         "techs",
			verify:       verifyTechs,
			method:       http.MethodGet,
			path:         "/techs/" + contractPlayer,
			responseBody: readContractFixture(t, "techs.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetTechs(context.Background(), contractPlayer)
			},
		},
		{
			name:         "progression",
			verify:       verifyProgression,
			method:       http.MethodGet,
			path:         "/progression/" + contractPlayer,
			responseBody: readContractFixture(t, "progression.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetProgression(context.Background(), contractPlayer)
			},
		},
		{
			name:         "banlist",
			verify:       verifyBanlist,
			method:       http.MethodGet,
			path:         "/banlist",
			responseBody: readContractFixture(t, "banlist.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetBanlist(context.Background(), nil)
			},
		},
		{
			name:         "banlist-filtered",
			verify:       verifyBanlist,
			method:       http.MethodGet,
			path:         "/banlist",
			query:        "active=true&userId=" + contractPlayer,
			responseBody: readContractFixture(t, "banlist.json"),
			invoke: func(client *Client) (any, error) {
				return client.GetBanlist(context.Background(), map[string]string{
					"active": "true",
					"userId": contractPlayer,
				})
			},
		},
		{
			name:         "give-items",
			verify:       verifyGiveItems,
			method:       http.MethodPost,
			path:         "/give/items/" + contractPlayer,
			requestBody:  `{"Items":[{"ItemID":"Money","Count":1},{"ItemID":"Wood","Count":2}]}`,
			responseBody: postResponse(t, postResponses, "/give/items/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.GiveItems(context.Background(), contractPlayer,
					GiveItem{ItemID: "Money", Count: 1},
					GiveItem{ItemID: "Wood", Count: 2},
				)
			},
		},
		{
			name:         "give-pals",
			verify:       verifyGivePals,
			method:       http.MethodPost,
			path:         "/give/pals/" + contractPlayer,
			requestBody:  `{"Pals":[{"PalID":"Foxparks","Level":12}]}`,
			responseBody: postResponse(t, postResponses, "/give/pals/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.GivePals(context.Background(), contractPlayer, GivePal{PalID: "Foxparks", Level: 12})
			},
		},
		{
			name:         "give-paltemplate",
			verify:       verifyGivePalTemplates,
			method:       http.MethodPost,
			path:         "/give/paltemplate/" + contractPlayer,
			requestBody:  `{"PalTemplates":["ArenaBoss.json"]}`,
			responseBody: postResponse(t, postResponses, "/give/paltemplate/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.GivePalTemplates(context.Background(), contractPlayer, "ArenaBoss.json")
			},
		},
		{
			name:         "give-paleggs",
			verify:       verifyGivePalEggs,
			method:       http.MethodPost,
			path:         "/give/paleggs/" + contractPlayer,
			requestBody:  `{"PalEggs":[{"EggID":"PalEgg_Fire_01","PalID":"Foxparks","Level":12}]}`,
			responseBody: postResponse(t, postResponses, "/give/paleggs/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.GivePalEggs(context.Background(), contractPlayer, GivePalEgg{
					EggID: "PalEgg_Fire_01",
					PalID: "Foxparks",
					Level: 12,
				})
			},
		},
		{
			name:         "give-progression",
			verify:       verifyGiveProgression,
			method:       http.MethodPost,
			path:         "/give/progression/" + contractPlayer,
			requestBody:  `{"EXP":1000}`,
			responseBody: postResponse(t, postResponses, "/give/progression/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.GiveProgression(context.Background(), contractPlayer, GiveProgressionRequest{EXP: 1000})
			},
		},
		{
			name:         "learntech",
			verify:       verifyLearnTech,
			method:       http.MethodPost,
			path:         "/learntech/" + contractPlayer,
			requestBody:  `{"Technology":"Technology_1"}`,
			responseBody: postResponse(t, postResponses, "/learntech/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.LearnTech(context.Background(), contractPlayer, "Technology_1")
			},
		},
		{
			name:         "forgettech",
			verify:       verifyForgetTech,
			method:       http.MethodPost,
			path:         "/forgettech/" + contractPlayer,
			requestBody:  `{"Technology":"All"}`,
			responseBody: postResponse(t, postResponses, "/forgettech/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.ForgetTech(context.Background(), contractPlayer, "All")
			},
		},
		{
			name:         "deletebase",
			verify:       verifyDeleteBase,
			method:       http.MethodPost,
			path:         "/deletebase/" + contractBaseID,
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/deletebase/"+contractBaseID),
			invoke: func(client *Client) (any, error) {
				return client.DeleteBase(context.Background(), contractBaseID)
			},
		},
		{
			name:         "summon-pal",
			verify:       verifySummonPal,
			method:       http.MethodPost,
			path:         "/summon/pal",
			requestBody:  `{"PalID":"Foxparks","X":230,"Y":-486,"Z":4097,"Level":12,"Uncapturable":true,"DisableAI":true,"DisableDamageMeter":true,"DisableStatuses":["Burn"]}`,
			responseBody: postResponse(t, postResponses, "/summon/pal"),
			invoke: func(client *Client) (any, error) {
				return client.SummonPal(context.Background(), &SummonPalRequest{
					PalID:              "Foxparks",
					X:                  230,
					Y:                  -486,
					Z:                  4097,
					Level:              12,
					Uncapturable:       true,
					DisableAI:          true,
					DisableDamageMeter: true,
					DisableStatuses:    []string{"Burn"},
				})
			},
		},
		{
			name:         "summon-npc",
			verify:       verifySummonNPC,
			method:       http.MethodPost,
			path:         "/summon/npc",
			requestBody:  `{"NPCID":"PIDF_Soldier_AssaultRifle","X":230,"Y":-486,"Z":4097,"Level":30,"Uncapturable":true,"DisableAI":true}`,
			responseBody: postResponse(t, postResponses, "/summon/npc"),
			invoke: func(client *Client) (any, error) {
				return client.SummonNPC(context.Background(), &SummonNPCRequest{
					NPCID:        "PIDF_Soldier_AssaultRifle",
					X:            230,
					Y:            -486,
					Z:            4097,
					Level:        30,
					Uncapturable: true,
					DisableAI:    true,
				})
			},
		},
		{
			name:         "ban",
			verify:       verifyBan,
			method:       http.MethodPost,
			path:         "/ban/" + contractPlayer,
			requestBody:  `{"Reason":"Rule violation"}`,
			responseBody: postResponse(t, postResponses, "/ban/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Ban(context.Background(), contractPlayer, "Rule violation", false)
			},
		},
		{
			name:         "ban-with-ip",
			verify:       verifyBan,
			method:       http.MethodPost,
			path:         "/ban/" + contractPlayer,
			requestBody:  `{"Reason":"Rule violation","IP":true}`,
			responseBody: postResponse(t, postResponses, "/ban/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Ban(context.Background(), contractPlayer, "Rule violation", true)
			},
		},
		{
			name:         "ban-empty",
			verify:       verifyBan,
			method:       http.MethodPost,
			path:         "/ban/" + contractPlayer,
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/ban/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Ban(context.Background(), contractPlayer, "", false)
			},
		},
		{
			name:         "unban",
			verify:       verifyUnban,
			method:       http.MethodPost,
			path:         "/unban/" + contractPlayer,
			requestBody:  `{"Reason":"Appeal accepted"}`,
			responseBody: postResponse(t, postResponses, "/unban/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Unban(context.Background(), contractPlayer, "Appeal accepted")
			},
		},
		{
			name:         "unban-empty",
			verify:       verifyUnban,
			method:       http.MethodPost,
			path:         "/unban/" + contractPlayer,
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/unban/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Unban(context.Background(), contractPlayer, "")
			},
		},
		{
			name:         "banip",
			verify:       verifyBanIP,
			method:       http.MethodPost,
			path:         "/banip/" + contractIP,
			requestBody:  `{"Reason":"Rule violation","UserId":"user123"}`,
			responseBody: postResponse(t, postResponses, "/banip/"+contractIP),
			invoke: func(client *Client) (any, error) {
				return client.BanIP(context.Background(), contractIP, &BanIPRequest{
					Reason: "Rule violation",
					UserId: "user123",
				})
			},
		},
		{
			name:         "banip-empty",
			verify:       verifyBanIP,
			method:       http.MethodPost,
			path:         "/banip/" + contractIP,
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/banip/"+contractIP),
			invoke: func(client *Client) (any, error) {
				return client.BanIP(context.Background(), contractIP, nil)
			},
		},
		{
			name:         "unbanip",
			verify:       verifyUnbanIP,
			method:       http.MethodPost,
			path:         "/unbanip/" + contractIP,
			requestBody:  `{"Reason":"Appeal accepted"}`,
			responseBody: postResponse(t, postResponses, "/unbanip/"+contractIP),
			invoke: func(client *Client) (any, error) {
				return client.UnbanIP(context.Background(), contractIP, &UnbanIPRequest{Reason: "Appeal accepted"})
			},
		},
		{
			name:         "unbanip-empty",
			verify:       verifyUnbanIP,
			method:       http.MethodPost,
			path:         "/unbanip/" + contractIP,
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/unbanip/"+contractIP),
			invoke: func(client *Client) (any, error) {
				return client.UnbanIP(context.Background(), contractIP, nil)
			},
		},
		{
			name:         "kick",
			verify:       verifyKick,
			method:       http.MethodPost,
			path:         "/kick/" + contractPlayer,
			requestBody:  `{"Reason":"Please reconnect"}`,
			responseBody: postResponse(t, postResponses, "/kick/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Kick(context.Background(), contractPlayer, "Please reconnect")
			},
		},
		{
			name:         "kick-empty",
			verify:       verifyKick,
			method:       http.MethodPost,
			path:         "/kick/" + contractPlayer,
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/kick/"+contractPlayer),
			invoke: func(client *Client) (any, error) {
				return client.Kick(context.Background(), contractPlayer, "")
			},
		},
		{
			name:         "broadcast",
			verify:       verifyBroadcast,
			method:       http.MethodPost,
			path:         "/Broadcast",
			requestBody:  `{"Message":"Restart in 15 minutes."}`,
			responseBody: postResponse(t, postResponses, "/Broadcast"),
			invoke: func(client *Client) (any, error) {
				return client.Broadcast(context.Background(), "Restart in 15 minutes.")
			},
		},
		{
			name:         "alert",
			verify:       verifyAlert,
			method:       http.MethodPost,
			path:         "/Alert",
			requestBody:  `{"Message":"Restart now."}`,
			responseBody: postResponse(t, postResponses, "/Alert"),
			invoke: func(client *Client) (any, error) {
				return client.Alert(context.Background(), "Restart now.")
			},
		},
		{
			name:         "reloadconfig",
			verify:       verifyReloadConfig,
			method:       http.MethodPost,
			path:         "/ReloadConfig",
			requestBody:  `{}`,
			responseBody: postResponse(t, postResponses, "/ReloadConfig"),
			invoke: func(client *Client) (any, error) {
				return client.ReloadConfig(context.Background())
			},
		},
		{
			name:         "send-player-message",
			verify:       verifySendPlayerMessage,
			method:       http.MethodPost,
			path:         "/SendPlayerMessage",
			requestBody:  `{"SendType":"PlayerChat","Message":"Hello","UserID":"steam_76561198012345678"}`,
			responseBody: postResponse(t, postResponses, "/SendPlayerMessage"),
			invoke: func(client *Client) (any, error) {
				return client.SendPlayerMessage(context.Background(), &SendPlayerMessageRequest{
					SendType: "PlayerChat",
					Message:  "Hello",
					UserID:   contractPlayer,
				})
			},
		},
		{
			name:         "send-player-message-bulk",
			verify:       verifySendPlayerMessage,
			method:       http.MethodPost,
			path:         "/SendPlayerMessage",
			requestBody:  `{"SendType":"PlayerChat","Message":"Hello","UserIDs":["steam_76561198012345678"]}`,
			responseBody: postResponse(t, postResponses, "/SendPlayerMessage"),
			invoke: func(client *Client) (any, error) {
				return client.SendPlayerMessage(context.Background(), &SendPlayerMessageRequest{
					SendType: "PlayerChat",
					Message:  "Hello",
					UserIDs:  []string{contractPlayer},
				})
			},
		},
	}
}

func resultAs[T any](t *testing.T, result any) *T {
	t.Helper()
	typed, ok := result.(*T)
	if !ok {
		t.Fatalf("unexpected result type %T", result)
	}
	return typed
}

func verifyVersion(t *testing.T, result any) {
	t.Helper()
	version := resultAs[VersionInfo](t, result)
	if version.Major != 0 || version.Minor != 8 || version.Patch != 1 || version.Build != 1234 ||
		version.Version != "0.8.1" || version.VersionLong != "0.8.1.1234" || version.Beta {
		t.Fatalf("unexpected version: %+v", version)
	}
}

func verifyGuilds(t *testing.T, result any) {
	t.Helper()
	response := resultAs[GuildsResponse](t, result)
	if response.Meta.GuildCount != 1 {
		t.Fatalf("unexpected guilds meta: %+v", response.Meta)
	}
	guild, ok := response.Guilds[contractGuildID]
	if !ok || guild.Name != "Builders" || guild.Level != 5 || guild.CampCount != 1 || guild.MemberCount != 2 {
		t.Fatalf("unexpected guild summary: %+v", response.Guilds)
	}
	if guild.Admin.ID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" || guild.Admin.Name != "Alice" {
		t.Fatalf("unexpected guild admin: %+v", guild.Admin)
	}
	if len(guild.Members) != 2 || guild.Members[0] != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" {
		t.Fatalf("unexpected guild members: %+v", guild.Members)
	}
	if len(guild.Camps) != 1 || guild.Camps[0].ID != contractBaseID ||
		guild.Camps[0].WorldPos != (Coordinates{X: 230.5, Y: -486.25, Z: 4097}) ||
		guild.Camps[0].MapPos != (Coordinates{X: 115.25, Y: -243.125, Z: 0}) {
		t.Fatalf("unexpected guild camps: %+v", guild.Camps)
	}
}

func verifyGuild(t *testing.T, result any) {
	t.Helper()
	guild := resultAs[GuildDetail](t, result)
	if guild.Name != "Builders" || guild.Level != 5 || guild.MemberCount != 1 || guild.CampCount != 1 {
		t.Fatalf("unexpected guild: %+v", guild)
	}
	if guild.Admin.ID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" || guild.Admin.Name != "Alice" {
		t.Fatalf("unexpected guild admin: %+v", guild.Admin)
	}
	if len(guild.Members) != 1 || guild.Members[0] != (GuildMember{
		PlayerUID:  "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09",
		PlayerName: "Alice",
		Status:     "Online",
	}) {
		t.Fatalf("unexpected guild members: %+v", guild.Members)
	}
	verifyGuildStorage(t, guild.Items)
	verifyGuildProgress(t, guild.Expeditions, guild.Laboratory)
	if len(guild.Camps) != 1 {
		t.Fatalf("unexpected guild camps: %+v", guild.Camps)
	}
	verifyGuildCamp(t, guild.Camps[0])
}

func verifyGuildStorage(t *testing.T, storage GuildStorage) {
	t.Helper()
	if storage.ContainerID != "guild-container-1" || storage.Current != 1 || storage.Max != 30 {
		t.Fatalf("unexpected guild storage: %+v", storage)
	}
	if slot, ok := storage.Slots["0"]; !ok || slot != (GuildSlot{ItemID: "Money", Count: 5}) {
		t.Fatalf("unexpected guild storage slots: %+v", storage.Slots)
	}
}

func verifyGuildProgress(t *testing.T, expeditions GuildExpeditions, laboratory GuildLaboratory) {
	t.Helper()
	if expeditions.Finished != 1 || !expeditions.Missions["Mission_1"] {
		t.Fatalf("unexpected guild expeditions: %+v", expeditions)
	}
	research, ok := laboratory.Researches["Research_1"]
	if laboratory.CurrentResearch != "Research_1" || !ok ||
		research != (ResearchProgress{WorkAmount: 5, RequiredWorkAmount: 10, Percentage: 0.5}) {
		t.Fatalf("unexpected guild laboratory: %+v", laboratory)
	}
}

func verifyGuildCamp(t *testing.T, camp GuildCampDetail) {
	t.Helper()
	if camp.ID != contractBaseID || camp.Level != 3 || camp.State != "Normal" || camp.Buildings != "" ||
		camp.WorldPos != (Coordinates{X: 230.5, Y: -486.25, Z: 4097}) ||
		camp.MapPos != (Coordinates{X: 115.25, Y: -243.125, Z: 0}) {
		t.Fatalf("unexpected guild camp: %+v", camp)
	}
	worker, ok := camp.Pals["pal-1"]
	if !ok {
		t.Fatalf("unexpected guild camp pals: %+v", camp.Pals)
	}
	verifyGuildCampPal(t, worker)
}

func verifyGuildCampPal(t *testing.T, worker GuildCampPal) {
	t.Helper()
	if worker.Nickname != "Lamball" || worker.PalID != "SheepBall" || worker.NpcID != "NPC_SheepBall" ||
		worker.Gender != "Male" || worker.Level != 12 || worker.Shiny || worker.PhysicalHealth != "Healthy" {
		t.Fatalf("unexpected guild camp pal: %+v", worker)
	}
	if worker.San != 100 || worker.Friendship != 10 || len(worker.ActiveSkills) != 1 ||
		worker.ActiveSkills[0] != "Skill_1" || len(worker.LearntSkills) != 2 || len(worker.Passives) != 1 ||
		worker.Passives[0] != "Passive_1" {
		t.Fatalf("unexpected guild camp pal skills: %+v", worker)
	}
}

func verifyPlayers(t *testing.T, result any) {
	t.Helper()
	response := resultAs[PlayersResponse](t, result)
	if response.Meta.PlayerCount != 1 || response.Meta.OnlineCount != 1 {
		t.Fatalf("unexpected players meta: %+v", response.Meta)
	}
	if len(response.Players) != 1 {
		t.Fatalf("unexpected players: %+v", response.Players)
	}
	verifyPlayerInfo(t, response.Players[0])
}

func verifyPlayer(t *testing.T, result any) {
	t.Helper()
	verifyPlayerInfo(t, *resultAs[PlayerInfo](t, result))
}

func verifyPlayerInfo(t *testing.T, player PlayerInfo) {
	t.Helper()
	if player.Name != "Alice" || player.IP != "203.0.113.7" ||
		player.PlayerUID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" ||
		player.UserId != contractPlayer || player.GuildName != "Builders" ||
		player.GuildUUID != contractGuildID || player.Status != "Online" ||
		player.WorldLocation != (Coordinates{X: 230.5, Y: -486.25, Z: 4097}) ||
		player.MapLocation != (Coordinates{X: 115.25, Y: -243.125, Z: 0}) {
		t.Fatalf("unexpected player: %+v", player)
	}
}

func verifyPals(t *testing.T, result any) {
	t.Helper()
	response := resultAs[PlayerPalsResponse](t, result)
	meta := response.Meta
	if meta.PlayerUID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" || meta.Player != contractPlayer ||
		meta.TeamCount != 1 || meta.PalboxCount != 0 || meta.BaseCampCount != 1 {
		t.Fatalf("unexpected pals meta: %+v", meta)
	}
	pal, ok := response.Pals.Team["pal-1"]
	if !ok || pal.PalID != "SheepBall" || pal.Nickname != "Lamball" || pal.Level != 12 || pal.Exp != 1234 ||
		pal.Shiny || pal.FriendshipPoints != 10 || pal.PhysicalHealth != "Healthy" || pal.SAN != 90 ||
		pal.HP != 100 || pal.TeamSlotIndex != 0 || len(pal.ActiveSkills) != 1 ||
		pal.ActiveSkills[0] != "Skill_1" || len(pal.LearntSkills) != 2 ||
		pal.LearntSkills[1] != "Skill_2" || len(pal.Passives) != 0 ||
		pal.PalSouls != (PalSouls{Health: 1, Attack: 2, Defense: 3, CraftSpeed: 4}) ||
		pal.IVs != (PalIVs{Health: 0.5, AttackMelee: 0.4, AttackShot: 0.3, Defense: 0.2}) ||
		pal.ExtraWorkSuitabilities["Transporting"] != 3 {
		t.Fatalf("unexpected team pal: %+v", pal)
	}
	if len(response.Pals.BaseCamps) != 1 {
		t.Fatalf("unexpected base camps: %+v", response.Pals.BaseCamps)
	}
	camp := response.Pals.BaseCamps[0]
	if camp.ID != contractBaseID || camp.Level != 3 || camp.State != "Normal" ||
		camp.WorldPos != (Coordinates{X: 230.5, Y: -486.25, Z: 4097}) ||
		camp.MapPos != (Coordinates{X: 115.25, Y: -243.125, Z: 0}) {
		t.Fatalf("unexpected base camp: %+v", camp)
	}
	worker, ok := camp.Pals["worker-1"]
	if !ok || worker.PalID != "Foxparks" || worker.Level != 12 || worker.BaseCampSlotIndex != 2 {
		t.Fatalf("unexpected base camp pals: %+v", camp.Pals)
	}
}

func verifyItems(t *testing.T, result any) {
	t.Helper()
	response := resultAs[PlayerItemsResponse](t, result)
	if response.Meta.PlayerUID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" || response.Meta.Player != contractPlayer {
		t.Fatalf("unexpected items meta: %+v", response.Meta)
	}
	items := response.Inventory.Items
	if !items.Available || items.ContainerID != "player-items" || items.UsedSlots != 1 ||
		items.MaxSlots != 30 || items.FreeSlots != 29 {
		t.Fatalf("unexpected items inventory: %+v", items)
	}
	if slot, ok := items.Slots["0"]; !ok || slot != (InventorySlot{ItemID: "Money", Count: 5}) {
		t.Fatalf("unexpected item slots: %+v", items.Slots)
	}
	if response.Inventory.KeyItems.Available || response.Inventory.Weapons.Available ||
		response.Inventory.Armor.Available || response.Inventory.Food.Available ||
		response.Inventory.DropSlot.Available {
		t.Fatalf("unexpected inventory sections: %+v", response.Inventory)
	}
}

func verifyTechs(t *testing.T, result any) {
	t.Helper()
	response := resultAs[PlayerTechsResponse](t, result)
	if response.Meta.PlayerUID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" ||
		response.Meta.Player != contractPlayer || response.Meta.UnlockedCount != 2 ||
		response.Meta.LockedCount != 1 || response.Meta.TotalCount != 3 {
		t.Fatalf("unexpected techs meta: %+v", response.Meta)
	}
	if len(response.Techs.Unlocked) != 2 || response.Techs.Unlocked[0] != "Technology_1" ||
		response.Techs.Unlocked[1] != "Technology_2" {
		t.Fatalf("unexpected unlocked techs: %+v", response.Techs.Unlocked)
	}
}

func verifyProgression(t *testing.T, result any) {
	t.Helper()
	response := resultAs[PlayerProgressionResponse](t, result)
	if response.Meta.PlayerUID != "6d2e8b40-73ef-4f11-9bb8-2e91a36e2f09" || response.Meta.Player != contractPlayer {
		t.Fatalf("unexpected progression meta: %+v", response.Meta)
	}
	data := response.Progression
	if data.Player != (ProgressionPlayer{Level: 42, Exp: 123456, UnusedStatusPoints: 3}) {
		t.Fatalf("unexpected player progression: %+v", data.Player)
	}
	if data.Currencies.Relics["CapturePower"] != 5 || data.Currencies.TechnologyPoints != 10 ||
		data.Currencies.AncientTechnologyPoints != 2 {
		t.Fatalf("unexpected progression currencies: %+v", data.Currencies)
	}
	if data.Bosses.TowerBossDefeatCounts["Boss_1"] != 2 || !data.Bosses.NormalBossDefeatFlags["Boss_2"] ||
		len(data.Bosses.RaidBossDefeatCounts) != 0 || data.Bosses.TotalBossDefeatCount != 3 ||
		data.Bosses.PredatorDefeatCount != 1 {
		t.Fatalf("unexpected progression bosses: %+v", data.Bosses)
	}
	if data.Captures.TribeCaptureCount != 7 || data.Captures.PalCaptureCounts["SheepBall"] != 4 ||
		data.Captures.PalCaptureBonusCounts["SheepBall"] != 1 || len(data.Captures.PalButcherCounts) != 0 {
		t.Fatalf("unexpected progression captures: %+v", data.Captures)
	}
	if data.Activities.CraftItemCounts["Money"] != 2 || data.Activities.NormalDungeonClearCount != 1 ||
		data.Activities.FirstFishingComplete {
		t.Fatalf("unexpected progression activities: %+v", data.Activities)
	}
}

func verifyBanlist(t *testing.T, result any) {
	t.Helper()
	response := resultAs[BanlistResponse](t, result)
	data := response.Banlist
	if data.Version != 1 || data.BannedMessage != "You are banned from this server." {
		t.Fatalf("unexpected banlist metadata: %+v", data)
	}
	if len(data.UserEntries) != 1 {
		t.Fatalf("unexpected banlist user entries: %+v", data.UserEntries)
	}
	user := data.UserEntries[0]
	if user.UserId != contractPlayer || !user.Active || user.UnbannedBy != nil {
		t.Fatalf("unexpected banlist user entry: %+v", user)
	}
	issuer := user.BannedBy
	if issuer.Type != "rest" || issuer.NameValue != "admin-token" || issuer.IP != "203.0.113.1" ||
		issuer.Reason != "Rule violation" || issuer.Timestamp.UTC != 1750000000 ||
		issuer.Timestamp.Year != 2026 || issuer.Timestamp.Month != 6 || issuer.Timestamp.Day != 15 {
		t.Fatalf("unexpected banlist user issuer: %+v", issuer)
	}
	if len(data.IPEntries) != 1 {
		t.Fatalf("unexpected banlist IP entries: %+v", data.IPEntries)
	}
	ip := data.IPEntries[0]
	if ip.IP != "198.51.100.9" || !ip.Active || ip.UnbannedBy != nil ||
		ip.BannedBy.Type != "rest" || ip.BannedBy.Reason != "Ban evasion" ||
		ip.BannedBy.Timestamp.UTC != 1750000001 {
		t.Fatalf("unexpected banlist IP entry: %+v", ip)
	}
}

func verifyGiveItems(t *testing.T, result any) {
	t.Helper()
	grant := resultAs[GrantResult](t, result)
	if grant.Granted.Items != 3 {
		t.Fatalf("unexpected grant result: %+v", grant)
	}
}

func verifyGivePals(t *testing.T, result any) {
	t.Helper()
	grant := resultAs[GrantResult](t, result)
	if grant.Granted.Pals != 1 {
		t.Fatalf("unexpected grant result: %+v", grant)
	}
}

func verifyGivePalTemplates(t *testing.T, result any) {
	t.Helper()
	grant := resultAs[GrantResult](t, result)
	if grant.Granted.PalTemplates != 1 {
		t.Fatalf("unexpected grant result: %+v", grant)
	}
}

func verifyGivePalEggs(t *testing.T, result any) {
	t.Helper()
	grant := resultAs[GrantResult](t, result)
	if grant.Granted.PalEggs != 1 {
		t.Fatalf("unexpected grant result: %+v", grant)
	}
}

func verifyGiveProgression(t *testing.T, result any) {
	t.Helper()
	grant := resultAs[GrantResult](t, result)
	if grant.Granted.EXP != 1000 || grant.Totals.TechnologyPoints != 10 {
		t.Fatalf("unexpected progression grant result: %+v", grant)
	}
}

func verifyLearnTech(t *testing.T, result any) {
	t.Helper()
	response := resultAs[LearnTechResponse](t, result)
	if response.UnlockedCount != 1 || len(response.Unlocked) != 1 ||
		response.Unlocked[0] != "Technology_1" || len(response.Skipped) != 0 {
		t.Fatalf("unexpected learn tech response: %+v", response)
	}
}

func verifyForgetTech(t *testing.T, result any) {
	t.Helper()
	response := resultAs[ForgetTechResponse](t, result)
	if response.ForgottenCount != 1 || !response.Forgotten.All || len(response.Forgotten.IDs) != 0 ||
		len(response.Skipped) != 0 {
		t.Fatalf("unexpected forget tech response: %+v", response)
	}
}

func verifyDeleteBase(t *testing.T, result any) {
	t.Helper()
	response := resultAs[DeleteBaseResponse](t, result)
	if response.BaseCamp != (DeleteBaseCamp{ID: contractBaseID, Summary: "Builders camp"}) ||
		response.Deleted != (DeleteBaseDeleted{
			BaseCampPals:      1,
			StorageContainers: 2,
			ItemStacks:        3,
			ItemCount:         30,
			Buildings:         4,
			PalBox:            true,
		}) || response.Archive != "archive.zip" {
		t.Fatalf("unexpected delete base response: %+v", response)
	}
}

func verifySummonPal(t *testing.T, result any) {
	t.Helper()
	response := resultAs[SummonPalResponse](t, result)
	summoned := response.Summoned
	if summoned.Type != "Pal" || summoned.PalID != "Foxparks" || summoned.Level != 12 ||
		summoned.Uncapturable || summoned.DisableAI || !summoned.DamageMeter ||
		summoned.X != 230 || summoned.Y != -486 || summoned.Z != 4097 {
		t.Fatalf("unexpected summon pal response: %+v", response)
	}
}

func verifySummonNPC(t *testing.T, result any) {
	t.Helper()
	response := resultAs[SummonNPCResponse](t, result)
	summoned := response.Summoned
	if summoned.Type != "NPC" || summoned.NPCID != "PIDF_Soldier_AssaultRifle" || summoned.Level != 1 ||
		summoned.Uncapturable || summoned.DisableAI || summoned.X != 230 || summoned.Y != -486 || summoned.Z != 4097 {
		t.Fatalf("unexpected summon npc response: %+v", response)
	}
}

func verifyBan(t *testing.T, result any) {
	t.Helper()
	response := resultAs[BanResponse](t, result)
	if !response.Success || response.UserId != contractPlayer || !response.IP ||
		response.BannedIP != contractIP || response.Kicked != 1 {
		t.Fatalf("unexpected ban response: %+v", response)
	}
}

func verifyUnban(t *testing.T, result any) {
	t.Helper()
	response := resultAs[UnbanResponse](t, result)
	if !response.Success || response.UserId != contractPlayer {
		t.Fatalf("unexpected unban response: %+v", response)
	}
}

func verifyBanIP(t *testing.T, result any) {
	t.Helper()
	response := resultAs[BanIPResponse](t, result)
	if !response.Success || response.IP != contractIP || response.UserId != "user123" || response.Kicked != 1 {
		t.Fatalf("unexpected banip response: %+v", response)
	}
}

func verifyUnbanIP(t *testing.T, result any) {
	t.Helper()
	response := resultAs[UnbanIPResponse](t, result)
	if !response.Success || response.IP != contractIP {
		t.Fatalf("unexpected unbanip response: %+v", response)
	}
}

func verifyKick(t *testing.T, result any) {
	t.Helper()
	response := resultAs[KickResponse](t, result)
	if !response.Success || response.UserId != contractPlayer {
		t.Fatalf("unexpected kick response: %+v", response)
	}
}

func verifyBroadcast(t *testing.T, result any) {
	t.Helper()
	if response := resultAs[BroadcastResponse](t, result); !response.Success {
		t.Fatalf("unexpected broadcast response: %+v", response)
	}
}

func verifyAlert(t *testing.T, result any) {
	t.Helper()
	if response := resultAs[AlertResponse](t, result); !response.Success {
		t.Fatalf("unexpected alert response: %+v", response)
	}
}

func verifyReloadConfig(t *testing.T, result any) {
	t.Helper()
	if response := resultAs[ReloadConfigResponse](t, result); !response.Success {
		t.Fatalf("unexpected reload config response: %+v", response)
	}
}

func verifySendPlayerMessage(t *testing.T, result any) {
	t.Helper()
	response := resultAs[SendPlayerMessageResponse](t, result)
	if !response.Success || response.SentCount != 1 {
		t.Fatalf("unexpected send player message response: %+v", response)
	}
}

func newContractErrorServer(t *testing.T, endpoint contractEndpoint, status int) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertContractRequestMetadata(t, endpoint, r)
		assertContractRequestBody(t, endpoint, r)
		writeContractError(w, status)
	}))
}

func writeContractError(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"Error":{"Code":"ERROR_CODE","Message":"request failed","Details":{}}}`)
}

func newContractServer(t *testing.T, endpoint contractEndpoint) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertContractRequestMetadata(t, endpoint, r)
		assertContractRequestBody(t, endpoint, r)
		writeContractResponse(t, endpoint, w)
	}))
}

func assertContractRequestMetadata(t *testing.T, endpoint contractEndpoint, r *http.Request) {
	t.Helper()

	if r.Method != endpoint.method {
		t.Errorf("%s: method = %s, want %s", endpoint.name, r.Method, endpoint.method)
	}
	if want := contractPrefix + endpoint.path; r.URL.Path != want {
		t.Errorf("%s: path = %s, want %s", endpoint.name, r.URL.Path, want)
	}
	if r.URL.RawQuery != endpoint.query {
		t.Errorf("%s: query = %s, want %s", endpoint.name, r.URL.RawQuery, endpoint.query)
	}
	if got := r.Header.Get("Authorization"); got != "Bearer "+contractToken {
		t.Errorf("%s: Authorization = %q, want bearer token", endpoint.name, got)
	}
}

func assertContractRequestBody(t *testing.T, endpoint contractEndpoint, r *http.Request) {
	t.Helper()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("%s: reading request body: %v", endpoint.name, err)
		return
	}
	if endpoint.requestBody == "" {
		if len(body) != 0 {
			t.Errorf("%s: unexpected request body: %s", endpoint.name, body)
		}
		if got := r.Header.Get("Content-Type"); got != "" {
			t.Errorf("%s: unexpected Content-Type for empty body: %q", endpoint.name, got)
		}
		return
	}
	if got := r.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("%s: Content-Type = %q, want application/json", endpoint.name, got)
	}
	assertContractJSON(t, endpoint.name+" request", body, []byte(endpoint.requestBody))
}

func writeContractResponse(t *testing.T, endpoint contractEndpoint, w http.ResponseWriter) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	if endpoint.responseBody == "" {
		t.Errorf("%s: missing response fixture", endpoint.name)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, endpoint.responseBody)
}

func assertContractJSON(t *testing.T, name string, got, want []byte) {
	t.Helper()

	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Errorf("%s: invalid JSON: %v", name, err)
		return
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Errorf("%s: invalid expected JSON: %v", name, err)
		return
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("%s: got %s, want %s", name, got, want)
	}
}

func readContractFixture(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join("testdata", "contract", contractRevision, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read contract fixture %s: %v", path, err)
	}
	return strings.TrimSpace(string(data))
}

func readContractResponses(t *testing.T) map[string]string {
	t.Helper()

	var responses map[string]string
	data := readContractFixture(t, "post-success.json")
	if err := json.Unmarshal([]byte(data), &responses); err != nil {
		t.Fatalf("decode POST response fixtures: %v", err)
	}
	return responses
}

func postResponse(t *testing.T, responses map[string]string, path string) string {
	t.Helper()

	response, ok := responses[path]
	if !ok {
		t.Fatalf("missing POST response fixture for %s", path)
	}
	return response
}
