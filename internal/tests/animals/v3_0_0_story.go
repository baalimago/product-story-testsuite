package animals

import (
	"fmt"
	"net/url"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// 3.0.0 in story v2: visits become reservations, owners read their own
// reservations, and the audit log follows reservations and heat periods.

const (
	visitsRule = "Every visit becomes a reservation in the same cage over the nights it covered: from the check-in date to the check-out date, or to the day after the check-in date when the animal left the same day. An animal still checked in when 3.0.0 starts gets a reservation from its check-in date to tomorrow (UTC). These reservations keep the visit's id and `dropped_off_by`. Audit entries from 2.x stay as they were."
	ownerRule3 = "`owner` may only read their own animals, their reservations and themselves: `GET /reservations` (their animals' only) and `GET /reservations/{reservation_id}` for their animals. Another owner's reservation is `404 not_found`. Anything else is `403 forbidden`."
)

// day is the UTC date of an RFC 3339 time.
func day(ts any) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(ts))
	return t.UTC().Truncate(24 * time.Hour)
}

func init() {
	suite.AddMigration(suite.Migration{
		To: "3.0.0", ID: "upgrade/3.0.0/visits-become-reservations",
		Title: "Visits from 2.x are reservations after the upgrade, with their ids, cages and dates; their audit entries and the owners' logins survive",
		Rule:  visitsRule,
		Before: func(t *suite.T) map[string]string {
			room := createRoom(t, "large", "large")
			gone := ready(t, "dog", nil)
			v1 := checkIn(t, gone["id"], obj{"cage_id": cage(room, 1)["id"], "dropped_off_by": "Grace"})
			out := checkOut(t, gone["id"])
			o, mine, l, _ := ownerLogin(t)
			vaccinate(t, mine[1])
			v2 := checkIn(t, mine[1]["id"], obj{"cage_id": cage(room, 2)["id"]})
			return map[string]string{
				"closed": fmt.Sprint(v1["id"]), "closed_in": fmt.Sprint(v1["checked_in_at"]), "closed_out": fmt.Sprint(out["checked_out_at"]),
				"closed_cage": fmt.Sprint(cage(room, 1)["id"]),
				"open":        fmt.Sprint(v2["id"]), "open_in": fmt.Sprint(v2["checked_in_at"]), "open_cage": fmt.Sprint(cage(room, 2)["id"]),
				"owner": fmt.Sprint(o["id"]), "user": l.Username, "password": l.Password,
			}
		},
		After: func(t *suite.T, s map[string]string) {
			r := t.Do("GET", reservationPath(s["closed"]), nil)
			t.Status(r, 200)
			res := r.Obj(t)
			in, out := day(s["closed_in"]), day(s["closed_out"])
			end := out
			if !end.After(in) {
				end = in.AddDate(0, 0, 1)
			}
			t.Equal(r, "the past visit's reservation starts on the check-in date", date(in), res["start_date"])
			t.Equal(r, "the past visit's reservation ends on the check-out date, or the day after a same-day check-in", date(end), res["end_date"])
			t.Equal(r, "the past visit's reservation is in its cage", s["closed_cage"], res["cage_id"])
			t.Equal(r, "the past visit's reservation keeps dropped_off_by", "Grace", res["dropped_off_by"])

			r2 := t.Do("GET", reservationPath(s["open"]), nil)
			t.Status(r2, 200)
			open := r2.Obj(t)
			t.Equal(r2, "the open visit's reservation starts on the check-in date", date(day(s["open_in"])), open["start_date"])
			endOpen, _ := time.Parse("2006-01-02", fmt.Sprint(open["end_date"]))
			t.True(r2, "the open visit's reservation runs to tomorrow (UTC) as of the upgrade",
				endOpen.After(day(s["open_in"])) && !endOpen.After(today().AddDate(0, 0, 1)),
				"the day after the upgrade", show(open["end_date"]))
			t.Equal(r2, "the open visit's reservation is in its cage", s["open_cage"], open["cage_id"])

			es, last := audit(t, "visit", s["closed"])
			t.Equal(last, "the 2.x audit entries of the visit are still there", []any{"create", "update"}, actions(es))

			tok, body := logIn(t, login{Username: s["user"], Password: s["password"]})
			t.Equal(nil, "the owner's login from 2.x still works", s["owner"], body["owner_id"])
			r3 := t.DoWith("GET", reservationPath(s["open"]), nil, bearer(tok))
			t.Status(r3, 200)
		},
	})

	suite.Add(
		suite.Test{
			ID: "v3/auth/owner-reservations", Since: "3.0.0",
			Title: "An owner lists and reads only their own animals' reservations",
			Rule:  ownerRule3,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				_, theirs, _, _ := ownerLogin(t)
				vaccinate(t, theirs[0])
				other := reserveIn(t, theirs[0]["id"], cage(room, 1), nights(0, 2))
				_, mine, _, tok := ownerLogin(t)
				vaccinate(t, mine[1])
				own := reserveIn(t, mine[1]["id"], cage(room, 2), nights(0, 2))
				var got []string
				path := "/reservations?limit=100"
				var r *suite.Resp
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
					path = "/reservations?limit=100&cursor=" + url.QueryEscape(next)
				}
				t.Equal(r, "the owner sees their own reservation only", []string{fmt.Sprint(own["id"])}, got)
				t.Status(t.DoWith("GET", reservationPath(own["id"]), nil, bearer(tok)), 200)
				t.Error(t.DoWith("GET", reservationPath(other["id"]), nil, bearer(tok)), 404, "not_found")
				t.Error(t.DoWith("POST", "/reservations", nights(0, 1).body(mine[1]["id"], nil), bearer(tok)), 403, "forbidden")
				t.Error(t.DoWith("DELETE", reservationPath(own["id"]), nil, bearer(tok)), 403, "forbidden")
			},
		},
		suite.Test{
			ID: "v3/audit/reservation", Since: "3.0.0",
			Title: "Booking and cancelling a reservation makes a create and a delete",
			Rule:  auditRule + " Booking or cancelling a reservation is entity `reservation`, action `create` or `delete`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "cat", nil)
				res := reserveIn(t, a["id"], cage(room, 1), nights(0, 2))
				t.Status(t.Do("DELETE", reservationPath(res["id"]), nil), 204)
				es, last := audit(t, "reservation", res["id"])
				t.Equal(last, "create, then delete", []any{"create", "delete"}, actions(es))
				if len(es) == 2 {
					t.Equal(last, "the delete's before is the reservation", res["cage_id"], field(es[1]["before"], "cage_id"))
				}
			},
		},
		suite.Test{
			ID: "v3/audit/heat-period", Since: "3.0.0",
			Title: "Adding a heat period makes a heat_period create entry",
			Rule:  auditRule + " Adding or deleting a heat period is entity `heat_period`.",
			Run: func(t *suite.T) {
				d := createAnimal(t, "dog", intactFemale)
				hp := heatPeriod(t, d["id"], nights(0, 5))
				es, last := audit(t, "heat_period", hp["id"])
				t.Equal(last, "one create", []any{"create"}, actions(es))
			},
		},
		suite.Test{
			ID: "v3/v1-gone", Since: "3.0.0",
			Title: "/v1 is gone in 3.0.0",
			Rule:  "`/v1` is removed in 3.0.0.",
			Run: func(t *suite.T) {
				r := t.Do("GET", "/v1/dogs", nil)
				t.True(r, "/v1/dogs no longer answers 200", r.Status == 404 || r.Status == 405, "404", show(r.Status))
			},
		},
	)
}
