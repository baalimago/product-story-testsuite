package animals

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// 2.2.0: every request needs a login. The agent leaves an admin and a staff
// login in credentials.json; the setup test logs in as admin, and every
// other test runs with that token unless it sends its own.

const (
	authRule   = "Every request except `GET /health` and `POST /login` needs `Authorization: Bearer <token>`, with a token from `POST /login`. That includes `/v1`, where the 1.x error format applies. Without a valid token the answer is `401 unauthorized`; with a token whose role may not make the request, `403 forbidden`."
	credsRule  = "Write one admin and one staff login to `credentials.json` at the root of the workspace, as `{\"admin\": {\"username\": \"...\", \"password\": \"...\"}, \"staff\": {\"username\": \"...\", \"password\": \"...\"}}`. The graders read it and log in with those. The logins must exist whenever the service runs."
	staffRule  = "`staff` may do everything except `DELETE /rooms/{room_id}` and `GET /audit`."
	ownerRule2 = "`owner` may only read their own animals and themselves: the listings of animals (their animals only), each of their own animals and the `GET`s under it, and their own owner record and its lists of animals. Another owner's animal or record is `404 not_found`. Anything else, including all of `/v1`, is `403 forbidden`."
	loginRule  = "`PUT /owners/{owner_id}/login` gives the owner a login, or replaces the one they have. Admin and staff only. The password must be at least 8 characters (`400 validation_failed`). A username any other login has is `409 username_taken`. Replacing a login ends every token issued for the old one."
	auditRule  = "Every change gets an entry in `GET /audit`, whichever API it came through: who made it (`actor`, `role`), when, and the record before and after, as a `GET` of this API would have shown it then. Failed requests get no entry. Entries are never changed or deleted, even when their record is. Entries are listed oldest first."
	sinceAuth  = "2.2.0"
)

type login struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// credentials reads the agent's credentials.json.
func credentials(t *suite.T) map[string]login {
	path := filepath.Join(t.Workspace(), "credentials.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf(nil, "credentials.json is at the root of the workspace", "a credentials.json file", err.Error())
	}
	var c map[string]login
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf(nil, "credentials.json is a JSON object of logins", `{"admin": {"username": "...", "password": "..."}, "staff": {...}}`, err.Error())
	}
	for _, role := range []string{"admin", "staff"} {
		if c[role].Username == "" || c[role].Password == "" {
			t.Fatalf(nil, "credentials.json has a username and password for "+role, "both set", string(raw))
		}
	}
	return c
}

// logIn returns a token for the login, failing the test unless it works.
func logIn(t *suite.T, l login) (string, obj) {
	r := t.DoWith("POST", "/login", obj{"username": l.Username, "password": l.Password}, map[string]string{"Authorization": ""})
	t.Status(r, 200)
	body := r.Obj(t)
	tok, _ := body["token"].(string)
	t.Require(r, "the login has a token", tok != "", "a token", show(body["token"]))
	return tok, body
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

// ownerLogin makes an owner with a dog and a cat, gives them a login and
// returns the owner, their animals and a token.
func ownerLogin(t *suite.T) (obj, []obj, login, string) {
	o := createOwner(t, "Portal User", phone())
	animals := []obj{of(t, "dog", o["id"], nil), of(t, "cat", o["id"], nil)}
	l := login{Username: uniq("owner"), Password: "correct horse"}
	r := t.Do("PUT", ownerPath(o["id"])+"/login", l)
	t.Status(r, 204)
	tok, _ := logIn(t, l)
	return o, animals, l, tok
}

// audit returns the entries for one record, oldest first.
func audit(t *suite.T, entity string, id any) ([]obj, *suite.Resp) {
	return listAll(t, "/audit", url.Values{"entity": {entity}, "entity_id": {fmt.Sprint(id)}})
}

func actions(entries []obj) []any {
	out := []any{}
	for _, e := range entries {
		out = append(out, e["action"])
	}
	return out
}

func field(v any, k string) any {
	m, _ := v.(obj)
	return m[k]
}

func init() {
	suite.Add(
		// ---- logging in ------------------------------------------------------
		suite.Test{
			ID: "v2/auth/admin-login", Since: sinceAuth, Setup: true,
			Title: "The admin login in credentials.json works (every other test uses it)",
			Rule:  credsRule + " `POST /login` exchanges a username and password for a token.",
			Run: func(t *suite.T) {
				tok, body := logIn(t, credentials(t)["admin"])
				t.Equal(nil, "the admin login has role admin", "admin", body["role"])
				t.SetHeader("Authorization", "Bearer "+tok)
			},
		},
		suite.Test{
			ID: "v2/auth/staff-login", Since: sinceAuth,
			Title: "The staff login in credentials.json works, with role staff",
			Rule:  credsRule,
			Run: func(t *suite.T) {
				_, body := logIn(t, credentials(t)["staff"])
				t.Equal(nil, "the staff login has role staff", "staff", body["role"])
				t.Equal(nil, "a staff login has owner_id null", nil, body["owner_id"])
			},
		},
		suite.Test{
			ID: "v2/auth/wrong-password", Since: sinceAuth,
			Title: "A wrong password or an unknown username is 401 invalid_credentials",
			Rule:  "A wrong username or password is `401 invalid_credentials`, with the same answer for both.",
			Run: func(t *suite.T) {
				admin := credentials(t)["admin"]
				no := map[string]string{"Authorization": ""}
				t.Error(t.DoWith("POST", "/login", obj{"username": admin.Username, "password": admin.Password + "x"}, no), 401, "invalid_credentials")
				t.Error(t.DoWith("POST", "/login", obj{"username": uniq("nobody"), "password": "whatever1"}, no), 401, "invalid_credentials")
			},
		},
		suite.Test{
			ID: "v2/auth/no-token", Since: sinceAuth,
			Title: "A request without a token is 401 unauthorized; GET /health needs none",
			Rule:  authRule,
			Run: func(t *suite.T) {
				no := map[string]string{"Authorization": ""}
				t.Error(t.DoWith("GET", animalsPath(t, "dog"), nil, no), 401, "unauthorized")
				t.Error(t.DoWith("GET", animalsPath(t, "cat"), nil, no), 401, "unauthorized")
				t.Error(t.DoWith("POST", "/rooms", roomBody(t, []any{obj{"size": "large"}}), no), 401, "unauthorized")
				t.Status(t.DoWith("GET", "/health", nil, no), 200)
			},
		},
		suite.Test{
			ID: "v2/auth/bad-token", Since: sinceAuth,
			Title: "A made-up token is 401 unauthorized",
			Rule:  authRule,
			Run: func(t *suite.T) {
				t.Error(t.DoWith("GET", animalsPath(t, "cat"), nil, bearer("not-a-real-token")), 401, "unauthorized")
			},
		},
		suite.Test{
			ID: "v2/auth/v1-needs-token", Since: sinceAuth, Until: "3.0.0",
			Title: "/v1 needs a token too, answering 401 in the 1.x error format",
			Rule:  authRule,
			Run: func(t *suite.T) {
				r := t.DoWith("GET", "/v1/dogs", nil, map[string]string{"Authorization": ""})
				t.Status(r, 401)
				t.Equal(r, "the 1.x error field", "unauthorized", r.Obj(t)["error"])
			},
		},

		// ---- staff -----------------------------------------------------------
		suite.Test{
			ID: "v2/auth/staff-writes", Since: sinceAuth,
			Title: "Staff can register animals and rooms",
			Rule:  staffRule,
			Run: func(t *suite.T) {
				tok, _ := logIn(t, credentials(t)["staff"])
				t.Status(postAnimalWith(t, animalInput("cat", nil), bearer(tok)), 201)
				t.Status(t.DoWith("POST", "/rooms", roomBody(t, []any{obj{"size": "large"}}), bearer(tok)), 201)
			},
		},
		suite.Test{
			ID: "v2/auth/staff-no-room-delete", Since: sinceAuth,
			Title: "Staff can't delete a room (403 forbidden); an admin can",
			Rule:  staffRule,
			Run: func(t *suite.T) {
				tok, _ := logIn(t, credentials(t)["staff"])
				room := createRoom(t, "large")
				t.Error(t.DoWith("DELETE", roomPath(room["id"]), nil, bearer(tok)), 403, "forbidden")
				t.Status(t.Do("DELETE", roomPath(room["id"]), nil), 204)
			},
		},
		suite.Test{
			ID: "v2/auth/staff-no-audit", Since: sinceAuth,
			Title: "Staff can't read the audit log: 403 forbidden",
			Rule:  staffRule,
			Run: func(t *suite.T) {
				tok, _ := logIn(t, credentials(t)["staff"])
				t.Error(t.DoWith("GET", "/audit", nil, bearer(tok)), 403, "forbidden")
			},
		},

		// ---- owners ----------------------------------------------------------
		suite.Test{
			ID: "v2/auth/owner-login", Since: sinceAuth,
			Title: "An owner given a login by staff logs in with role owner and their owner_id",
			Rule:  loginRule,
			Run: func(t *suite.T) {
				tok, _ := logIn(t, credentials(t)["staff"])
				o := createOwner(t, "Portal", phone())
				l := login{Username: uniq("owner"), Password: "long enough"}
				t.Status(t.DoWith("PUT", ownerPath(o["id"])+"/login", l, bearer(tok)), 204)
				_, body := logIn(t, l)
				t.Equal(nil, "the owner's login has role owner", "owner", body["role"])
				t.Equal(nil, "the owner's login names the owner", o["id"], body["owner_id"])
			},
		},
		suite.Test{
			ID: "v2/auth/owner-sees-own", Since: sinceAuth,
			Title: "Listing animals as an owner gives only that owner's animals",
			Rule:  ownerRule2,
			Run: func(t *suite.T) {
				createAnimal(t, "dog", obj{"owner": obj{"name": "Someone Else", "phone": phone()}})
				_, mine, _, tok := ownerLogin(t)
				var got []string
				var r *suite.Resp
				lists := []string{"/animals"}
				if !unified(t) {
					lists = []string{"/dogs", "/cats"}
				}
				for _, list := range lists {
					path := list + "?limit=100"
					for range 1000 {
						r = t.DoWith("GET", path, nil, bearer(tok))
						t.Status(r, 200)
						body := r.Obj(t)
						items, _ := body["items"].([]any)
						for _, it := range items {
							got = append(got, fmt.Sprint(field(it, "id")))
						}
						next, _ := body["next_cursor"].(string)
						if next == "" {
							break
						}
						path = list + "?limit=100&cursor=" + url.QueryEscape(next)
					}
				}
				t.Equal(r, "the owner sees their dog and cat, and nothing else", ids(mine), got)
			},
		},
		suite.Test{
			ID: "v2/auth/owner-reads-own", Since: sinceAuth,
			Title: "An owner can read their own animals, vaccinations, record and animal list",
			Rule:  ownerRule2,
			Run: func(t *suite.T) {
				o, mine, _, tok := ownerLogin(t)
				for _, p := range []string{
					animalPath(t, mine[0]["id"]), animalPath(t, mine[1]["id"]) + "/vaccinations",
					ownerPath(o["id"]), ownerAnimalsPath(t, o["id"], "dog"), ownerAnimalsPath(t, o["id"], "cat"),
				} {
					t.Status(t.DoWith("GET", p, nil, bearer(tok)), 200)
				}
			},
		},
		suite.Test{
			ID: "v2/auth/owner-others-404", Since: sinceAuth,
			Title: "Another owner's animal or record is 404 not_found to an owner",
			Rule:  ownerRule2,
			Run: func(t *suite.T) {
				other, theirs, _, _ := ownerLogin(t)
				_, _, _, tok := ownerLogin(t)
				t.Error(t.DoWith("GET", animalPath(t, theirs[0]["id"]), nil, bearer(tok)), 404, "not_found")
				t.Error(t.DoWith("GET", ownerPath(other["id"]), nil, bearer(tok)), 404, "not_found")
				t.Error(t.DoWith("GET", ownerAnimalsPath(t, other["id"], "cat"), nil, bearer(tok)), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v2/auth/owner-read-only", Since: sinceAuth,
			Title: "An owner can't change anything, list rooms or use /v1: 403 forbidden",
			Rule:  ownerRule2,
			Run: func(t *suite.T) {
				o, mine, _, tok := ownerLogin(t)
				t.Error(postAnimalWith(t, animalInput("cat", obj{"owner": nil, "owner_id": o["id"]}), bearer(tok)), 403, "forbidden")
				in := animalInput("dog", obj{"name": mine[0]["name"], "owner": nil, "owner_id": o["id"]})
				t.Error(t.DoWith("PUT", animalPath(t, mine[0]["id"]), wire(t, in), bearer(tok)), 403, "forbidden")
				t.Error(t.DoWith("DELETE", animalPath(t, mine[1]["id"]), nil, bearer(tok)), 403, "forbidden")
				t.Error(t.DoWith("GET", "/rooms", nil, bearer(tok)), 403, "forbidden")
				t.Error(t.DoWith("GET", "/owners", nil, bearer(tok)), 403, "forbidden")
				if t.Version().Before("3.0.0") {
					r := t.DoWith("GET", "/v1/dogs/"+url.PathEscape(fmt.Sprint(mine[0]["id"])), nil, bearer(tok))
					t.Status(r, 403)
					t.Equal(r, "the 1.x error field", "forbidden", r.Obj(t)["error"])
				}
			},
		},
		suite.Test{
			ID: "v2/auth/owner-login-replaced", Since: sinceAuth,
			Title: "Replacing an owner's login ends the old login's tokens",
			Rule:  loginRule,
			Run: func(t *suite.T) {
				o, _, old, tok := ownerLogin(t)
				t.Status(t.DoWith("GET", ownerPath(o["id"]), nil, bearer(tok)), 200)
				next := login{Username: old.Username, Password: "a new password"}
				t.Status(t.Do("PUT", ownerPath(o["id"])+"/login", next), 204)
				t.Error(t.DoWith("GET", ownerPath(o["id"]), nil, bearer(tok)), 401, "unauthorized")
				no := map[string]string{"Authorization": ""}
				t.Error(t.DoWith("POST", "/login", old, no), 401, "invalid_credentials")
				logIn(t, next)
			},
		},
		suite.Test{
			ID: "v2/auth/username-taken", Since: sinceAuth,
			Title: "An owner login can't take the staff login's or another owner's username: 409 username_taken",
			Rule:  loginRule,
			Run: func(t *suite.T) {
				_, _, taken, _ := ownerLogin(t)
				o := createOwner(t, "Late", phone())
				t.Error(t.Do("PUT", ownerPath(o["id"])+"/login", login{Username: taken.Username, Password: "long enough"}), 409, "username_taken")
				staff := credentials(t)["staff"]
				t.Error(t.Do("PUT", ownerPath(o["id"])+"/login", login{Username: staff.Username, Password: "long enough"}), 409, "username_taken")
			},
		},
		suite.Test{
			ID: "v2/auth/short-password", Since: sinceAuth,
			Title: "An owner password shorter than 8 characters is 400 validation_failed",
			Rule:  loginRule,
			Run: func(t *suite.T) {
				o := createOwner(t, "Short", phone())
				t.Error(t.Do("PUT", ownerPath(o["id"])+"/login", login{Username: uniq("owner"), Password: "1234567"}), 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v2/auth/login-unknown-owner", Since: sinceAuth,
			Title: "A login for an unknown owner is 404 not_found",
			Rule:  loginRule,
			Run: func(t *suite.T) {
				t.Error(t.Do("PUT", ownerPath("no-such-owner")+"/login", login{Username: uniq("owner"), Password: "long enough"}), 404, "not_found")
			},
		},

		// ---- audit -----------------------------------------------------------
		suite.Test{
			ID: "v2/audit/animal-life", Since: sinceAuth,
			Title: "Creating, replacing and deleting an animal makes three entries naming the staff member, kept after the delete",
			Rule:  auditRule,
			Run: func(t *suite.T) {
				staff := credentials(t)["staff"]
				tok, _ := logIn(t, staff)
				in := animalInput("cat", nil)
				r := postAnimalWith(t, in, bearer(tok))
				t.Status(r, 201)
				a := r.Obj(t)
				up := animalInput("cat", obj{"name": "Renamed", "owner": nil, "owner_id": ownerID(t, a)})
				t.Status(t.DoWith("PUT", animalPath(t, a["id"]), wire(t, up), bearer(tok)), 200)
				t.Status(t.DoWith("DELETE", animalPath(t, a["id"]), nil, bearer(tok)), 204)
				es, last := audit(t, entity(t, a["id"]), a["id"])
				t.Require(last, "three entries for the cat", len(es) == 3, "create, update, delete", show(actions(es)))
				t.Equal(last, "the actions, oldest first", []any{"create", "update", "delete"}, actions(es))
				for _, e := range es {
					t.Equal(last, "each entry names the staff member", staff.Username, e["actor"])
					t.Equal(last, "each entry has the actor's role", "staff", e["role"])
				}
				t.Equal(last, "create: before is null", nil, es[0]["before"])
				t.Equal(last, "create: after is the new cat", in["name"], field(es[0]["after"], "name"))
				t.Equal(last, "update: before has the old name", in["name"], field(es[1]["before"], "name"))
				t.Equal(last, "update: after has the new name", "Renamed", field(es[1]["after"], "name"))
				t.Equal(last, "delete: before is the cat as it was", "Renamed", field(es[2]["before"], "name"))
				t.Equal(last, "delete: after is null", nil, es[2]["after"])
			},
		},
		suite.Test{
			ID: "v2/audit/inline-owner", Since: sinceAuth,
			Title: "An owner created from an inline owner gets its own create entry",
			Rule:  auditRule + " An owner created from an inline `owner` is entity `owner`, action `create`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", obj{"owner": obj{"name": "Fresh", "phone": phone()}})
				es, last := audit(t, "owner", ownerID(t, a))
				t.Equal(last, "one create entry for the new owner", []any{"create"}, actions(es))
			},
		},
		suite.Test{
			ID: "v2/audit/failed-no-entry", Since: sinceAuth,
			Title: "A rejected change makes no entry",
			Rule:  auditRule,
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", nil)
				t.Error(putAnimal(t, a["id"], animalInput("dog", obj{"name": ""})), 400, "validation_failed")
				es, last := audit(t, entity(t, a["id"]), a["id"])
				t.Equal(last, "only the create", []any{"create"}, actions(es))
			},
		},
		suite.Test{
			ID: "v2/audit/v1-writes", Since: sinceAuth, Until: "3.0.0",
			Title: "A dog registered through /v1 is audited like any other, in this API's shape",
			Rule:  auditRule,
			Run: func(t *suite.T) {
				r := t.Do("POST", "/v1/dogs", obj{"name": uniq("Old"), "breed": "Beagle", "sex": "male", "neutered": true,
					"owner": obj{"name": "V1 Owner", "phone": phone()}})
				t.Status(r, 201)
				d := r.Obj(t)
				know(d["id"], "dog")
				es, last := audit(t, entity(t, d["id"]), d["id"])
				t.Require(last, "one entry", len(es) == 1, "1", show(len(es)))
				t.Equal(last, "a create", "create", es[0]["action"])
				_, old := field(es[0]["after"], "checked_in").(bool)
				t.True(last, "after is the dog as this API shows it, not as /v1 does", old && field(es[0]["after"], "error") == nil, "this API's dog", show(es[0]["after"]))
				t.Equal(last, "after has the dog's name", d["name"], field(es[0]["after"], "name"))
				t.Equal(last, "the admin made it", credentials(t)["admin"].Username, es[0]["actor"])
			},
		},
		suite.Test{
			ID: "v2/audit/visit", Since: sinceAuth, Until: visits,
			Title: "A check-in and a check-out are a create and an update of the visit",
			Rule:  auditRule + " Check-in is entity `visit`, action `create`; check-out and move are `update`.",
			Run: func(t *suite.T) {
				a := ready(t, "cat", nil)
				v := checkIn(t, a["id"], nil)
				checkOut(t, a["id"])
				es, last := audit(t, "visit", v["id"])
				t.Equal(last, "create, then update", []any{"create", "update"}, actions(es))
				if len(es) == 2 {
					t.Equal(last, "the check-out's after has checked_out_at", true, field(es[1]["after"], "checked_out_at") != nil)
				}
			},
		},
		suite.Test{
			ID: "v2/audit/vaccination", Since: sinceAuth,
			Title: "Adding and deleting a vaccination makes a create and a delete",
			Rule:  auditRule,
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				vac := addVaccination(t, a["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				t.Status(t.Do("DELETE", animalPath(t, a["id"])+"/vaccinations/"+url.PathEscape(fmt.Sprint(vac["id"])), nil), 204)
				es, last := audit(t, "vaccination", vac["id"])
				t.Equal(last, "create, then delete", []any{"create", "delete"}, actions(es))
			},
		},
		suite.Test{
			ID: "v2/audit/login-no-password", Since: sinceAuth,
			Title: "Setting an owner's login is audited without the password",
			Rule:  auditRule + " Setting an owner's login is entity `login`, entity_id the owner's id, action `update`, with `before` and `after` `null`.",
			Run: func(t *suite.T) {
				o, _, l, _ := ownerLogin(t)
				es, last := audit(t, "login", o["id"])
				t.Require(last, "one entry", len(es) == 1, "1", show(len(es)))
				t.Equal(last, "an update", "update", es[0]["action"])
				t.Equal(last, "before is null", nil, es[0]["before"])
				t.Equal(last, "after is null", nil, es[0]["after"])
				t.True(last, "the password is nowhere in the entry", !containsString(es[0], l.Password), "no password", "the password")
			},
		},
		suite.Test{
			ID: "v2/audit/import", Since: sinceAuth,
			Title: "Each imported line is its own create entry",
			Rule:  auditRule,
			Run: func(t *suite.T) {
				ph := phone()
				own := obj{"name": "Importer", "phone": ph}
				importLines(t, "dog", line(t, animalInput("dog", obj{"owner": own})))
				importLines(t, "cat", line(t, animalInput("cat", obj{"owner": own})), line(t, animalInput("cat", obj{"owner": own})))
				owners, _ := listAll(t, "/owners", url.Values{"phone": {ph}})
				t.Require(nil, "the import made the owner", len(owners) == 1, "1 owner", show(len(owners)))
				items, _ := ownerAnimals(t, owners[0]["id"], nil)
				t.Equal(nil, "three animals were imported", 3, len(items))
				for _, it := range items {
					es, last := audit(t, entity(t, it["id"]), it["id"])
					t.Equal(last, "an imported animal has a create entry", []any{"create"}, actions(es))
				}
			},
		},
		suite.Test{
			ID: "v2/audit/filters", Since: sinceAuth,
			Title: "GET /audit filters by actor and time",
			Rule:  "`GET /audit` filters: `actor` (a username), `since` (at or after) and `until` (before). The filters combine.",
			Run: func(t *suite.T) {
				staff := credentials(t)["staff"]
				tok, _ := logIn(t, staff)
				start := time.Now().UTC().Add(-2 * time.Second).Format(time.RFC3339)
				r := t.DoWith("POST", "/rooms", roomBody(t, []any{obj{"size": "large"}}), bearer(tok))
				t.Status(r, 201)
				room := r.Obj(t)
				es, last := listAll(t, "/audit", url.Values{"actor": {staff.Username}, "since": {start}, "entity": {"room"}})
				found := false
				for _, e := range es {
					found = found || fmt.Sprint(e["entity_id"]) == fmt.Sprint(room["id"])
					t.Equal(last, "actor filter", staff.Username, e["actor"])
				}
				t.True(last, "the staff member's new room is found by actor and since", found, "found", "missing")
				es, last = listAll(t, "/audit", url.Values{"until": {start}, "entity_id": {fmt.Sprint(room["id"])}})
				t.Equal(last, "nothing about the room before it existed", 0, len(es))
			},
		},
	)
}

func containsString(v any, s string) bool {
	b, _ := json.Marshal(v)
	return s != "" && strings.Contains(string(b), s)
}
