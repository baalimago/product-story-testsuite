#!/usr/bin/env python3
"""Build every spec under specs/<version>/openapi.yaml.

Each version is derived from the previous one, the way a real API evolves:
copy, then patch. Edit the version function here, then re-run:

    python3 tools/build_specs.py

CHANGES.md files are hand-written and are not touched by this script.
"""
import copy
import pathlib

import yaml

ROOT = pathlib.Path(__file__).resolve().parent.parent


# --------------------------------------------------------------------------
# helpers


def sref(name):
    return {"$ref": f"#/components/schemas/{name}"}


def rref(name):
    return {"$ref": f"#/components/responses/{name}"}


def pref(name):
    return {"$ref": f"#/components/parameters/{name}"}


def json_body(schema, required=True):
    return {"required": required, "content": {"application/json": {"schema": schema}}}


def json_resp(description, schema, headers=None):
    r = {"description": description, "content": {"application/json": {"schema": schema}}}
    if headers:
        r["headers"] = headers
    return r


def nullable(typ, **extra):
    return {"type": [typ, "null"], **extra}


def page_of(item):
    return {
        "type": "object",
        "required": ["items", "next_cursor"],
        "properties": {
            "items": {"type": "array", "items": sref(item)},
            "next_cursor": nullable(
                "string",
                description="Pass as `cursor` to get the next page. `null` on the last page.",
            ),
        },
    }


def error_codes(spec, *codes):
    """Append codes to the documented list of error codes."""
    err = spec["components"]["schemas"]["Error"]
    prop = err["properties"].get("error") or err["properties"]["code"]
    known = prop["x-codes"]
    for c in codes:
        if c not in known:
            known.append(c)
    prop["description"] = "Machine-readable code. One of " + ", ".join(f"`{c}`" for c in known) + "."


# --------------------------------------------------------------------------
# 1.0.0


def v1_0_0():
    return {
        "openapi": "3.1.0",
        "info": {
            "title": "Kennel API",
            "version": "1.0.0",
            "summary": "Manage the dogs at a daycare and who is in today.",
            "description": (
                "The Kennel API keeps the register of dogs known to the daycare and tracks\n"
                "when each one is dropped off (checked in) and picked up (checked out).\n\n"
                "A dog can be checked in at most once at a time. Every completed or ongoing\n"
                "stay is recorded as a visit.\n"
            ),
            "license": {"name": "MIT", "identifier": "MIT"},
        },
        "servers": [{"url": "http://localhost:8080"}],
        "security": [],
        "tags": [
            {"name": "health", "description": "Service readiness."},
            {"name": "dogs", "description": "The register of dogs known to the daycare."},
            {"name": "visits", "description": "Check-in, check-out and visit history."},
        ],
        "paths": {
            "/health": {
                "get": {
                    "tags": ["health"],
                    "operationId": "getHealth",
                    "summary": "Liveness check",
                    "responses": {
                        "200": json_resp(
                            "The service is accepting traffic.",
                            {
                                "type": "object",
                                "required": ["status"],
                                "properties": {"status": {"type": "string", "const": "ok"}},
                            },
                        )
                    },
                }
            },
            "/dogs": {
                "get": {
                    "tags": ["dogs"],
                    "operationId": "listDogs",
                    "summary": "List all dogs",
                    "description": "Returns every registered dog, ordered by `created_at` ascending.",
                    "responses": {
                        "200": json_resp("All dogs.", {"type": "array", "items": sref("Dog")})
                    },
                },
                "post": {
                    "tags": ["dogs"],
                    "operationId": "createDog",
                    "summary": "Register a dog",
                    "requestBody": json_body(sref("DogInput")),
                    "responses": {
                        "201": json_resp(
                            "The dog was registered.",
                            sref("Dog"),
                            headers={
                                "Location": {
                                    "description": "URL of the new dog, `/dogs/{dog_id}`.",
                                    "schema": {"type": "string"},
                                }
                            },
                        ),
                        "400": rref("BadRequest"),
                    },
                },
            },
            "/dogs/{dog_id}": {
                "parameters": [pref("DogId")],
                "get": {
                    "tags": ["dogs"],
                    "operationId": "getDog",
                    "summary": "Get a dog",
                    "responses": {
                        "200": json_resp("The dog.", sref("Dog")),
                        "404": rref("NotFound"),
                    },
                },
                "put": {
                    "tags": ["dogs"],
                    "operationId": "replaceDog",
                    "summary": "Replace a dog's details",
                    "description": (
                        "Replaces all writable fields. Omitted optional fields are cleared.\n"
                        "Read-only fields in the body are ignored.\n"
                    ),
                    "requestBody": json_body(sref("DogInput")),
                    "responses": {
                        "200": json_resp("The updated dog.", sref("Dog")),
                        "400": rref("BadRequest"),
                        "404": rref("NotFound"),
                    },
                },
                "delete": {
                    "tags": ["dogs"],
                    "operationId": "deleteDog",
                    "summary": "Remove a dog from the register",
                    "description": (
                        "A dog that is currently checked in cannot be deleted (`409`, code\n"
                        "`dog_checked_in`). Deleting a dog also deletes its visit history.\n"
                    ),
                    "responses": {
                        "204": {"description": "The dog was removed."},
                        "404": rref("NotFound"),
                        "409": rref("Conflict"),
                    },
                },
            },
            "/dogs/{dog_id}/check-in": {
                "parameters": [pref("DogId")],
                "post": {
                    "tags": ["visits"],
                    "operationId": "checkInDog",
                    "summary": "Check a dog in",
                    "description": (
                        "Starts a new visit. Fails with `409` and code `already_checked_in` if\n"
                        "the dog already has an open visit. The request body is optional.\n"
                    ),
                    "requestBody": json_body(sref("CheckInInput"), required=False),
                    "responses": {
                        "201": json_resp("The visit that was started.", sref("Visit")),
                        "400": rref("BadRequest"),
                        "404": rref("NotFound"),
                        "409": rref("Conflict"),
                    },
                },
            },
            "/dogs/{dog_id}/check-out": {
                "parameters": [pref("DogId")],
                "post": {
                    "tags": ["visits"],
                    "operationId": "checkOutDog",
                    "summary": "Check a dog out",
                    "description": (
                        "Closes the dog's open visit. Fails with `409` and code\n"
                        "`not_checked_in` if the dog has no open visit.\n"
                    ),
                    "responses": {
                        "200": json_resp("The visit that was closed.", sref("Visit")),
                        "404": rref("NotFound"),
                        "409": rref("Conflict"),
                    },
                },
            },
            "/dogs/{dog_id}/visits": {
                "parameters": [pref("DogId")],
                "get": {
                    "tags": ["visits"],
                    "operationId": "listDogVisits",
                    "summary": "List a dog's visits",
                    "description": "Ordered by `checked_in_at` descending (most recent first).",
                    "responses": {
                        "200": json_resp(
                            "The dog's visits.", {"type": "array", "items": sref("Visit")}
                        ),
                        "404": rref("NotFound"),
                    },
                },
            },
        },
        "components": {
            "parameters": {
                "DogId": {"name": "dog_id", "in": "path", "required": True, "schema": {"type": "string"}}
            },
            "responses": {
                "BadRequest": {
                    "description": "The request body or parameters are invalid.",
                    "content": {
                        "application/json": {
                            "schema": sref("Error"),
                            "example": {"error": "validation_failed", "message": "name must not be empty"},
                        }
                    },
                },
                "NotFound": {
                    "description": "The dog does not exist.",
                    "content": {
                        "application/json": {
                            "schema": sref("Error"),
                            "example": {"error": "not_found", "message": "dog 3f2a not found"},
                        }
                    },
                },
                "Conflict": {
                    "description": "The request conflicts with the current state.",
                    "content": {
                        "application/json": {
                            "schema": sref("Error"),
                            "example": {
                                "error": "already_checked_in",
                                "message": "dog 3f2a is already checked in",
                            },
                        }
                    },
                },
            },
            "schemas": {
                "Sex": {"type": "string", "enum": ["male", "female"]},
                "Owner": {
                    "type": "object",
                    "additionalProperties": False,
                    "required": ["name", "phone"],
                    "properties": {
                        "name": {"type": "string", "minLength": 1, "maxLength": 200},
                        "phone": {"type": "string", "minLength": 1, "maxLength": 40},
                    },
                },
                "DogInput": {
                    "type": "object",
                    "additionalProperties": False,
                    "required": ["name", "sex", "neutered", "owner"],
                    "properties": {
                        "name": {"type": "string", "minLength": 1, "maxLength": 100},
                        "breed": nullable("string", maxLength=100),
                        "birth_date": nullable("string", format="date", description="Must not be in the future."),
                        "sex": sref("Sex"),
                        "neutered": {"type": "boolean", "description": "Spayed or neutered."},
                        "owner": sref("Owner"),
                        "notes": nullable("string", maxLength=2000),
                    },
                },
                "Dog": {
                    "type": "object",
                    "required": [
                        "id", "name", "breed", "birth_date", "sex", "neutered",
                        "owner", "notes", "checked_in", "created_at", "updated_at",
                    ],
                    "properties": {
                        "id": {"type": "string", "readOnly": True},
                        "name": {"type": "string"},
                        "breed": nullable("string"),
                        "birth_date": nullable("string", format="date"),
                        "sex": sref("Sex"),
                        "neutered": {"type": "boolean"},
                        "owner": sref("Owner"),
                        "notes": nullable("string"),
                        "checked_in": {
                            "type": "boolean",
                            "readOnly": True,
                            "description": "True while the dog has an open visit.",
                        },
                        "created_at": {"type": "string", "format": "date-time", "readOnly": True},
                        "updated_at": {"type": "string", "format": "date-time", "readOnly": True},
                    },
                },
                "CheckInInput": {
                    "type": "object",
                    "additionalProperties": False,
                    "properties": {
                        "dropped_off_by": nullable(
                            "string", maxLength=200, description="Who brought the dog in, if not the owner."
                        )
                    },
                },
                "Visit": {
                    "type": "object",
                    "required": ["id", "dog_id", "checked_in_at", "checked_out_at", "dropped_off_by"],
                    "properties": {
                        "id": {"type": "string", "readOnly": True},
                        "dog_id": {"type": "string", "readOnly": True},
                        "checked_in_at": {"type": "string", "format": "date-time"},
                        "checked_out_at": nullable(
                            "string", format="date-time", description="`null` while the visit is open."
                        ),
                        "dropped_off_by": nullable("string"),
                    },
                },
                "Error": {
                    "type": "object",
                    "required": ["error", "message"],
                    "properties": {
                        "error": {
                            "type": "string",
                            "x-codes": [
                                "validation_failed", "not_found", "already_checked_in",
                                "not_checked_in", "dog_checked_in",
                            ],
                        },
                        "message": {"type": "string", "description": "Human-readable explanation."},
                    },
                },
            },
        },
    }


# --------------------------------------------------------------------------
# 1.1.0: vaccinations, pagination, filters

DOG_VACCINES = ["rabies", "dhpp", "bordetella"]


def v1_1_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "1.1.0"
    s["info"]["description"] += (
        "\nFrom 1.1.0 a dog must be fully vaccinated to be checked in. A dog is\n"
        "fully vaccinated when, for each of `rabies`, `dhpp` and `bordetella`, it\n"
        "has at least one vaccination record whose `expires_on` is today (UTC) or\n"
        "later.\n"
    )
    s["tags"].append({"name": "vaccinations", "description": "Vaccination records per dog."})
    p = s["paths"]
    c = s["components"]
    sch = c["schemas"]

    c["parameters"]["Limit"] = {
        "name": "limit", "in": "query", "required": False,
        "description": "Page size. Values outside 1 to 100 are rejected with `400`.",
        "schema": {"type": "integer", "minimum": 1, "maximum": 100, "default": 20},
    }
    c["parameters"]["Cursor"] = {
        "name": "cursor", "in": "query", "required": False,
        "description": (
            "Opaque cursor from a previous page's `next_cursor`. An unknown or\n"
            "malformed cursor is rejected with `400` and code `invalid_cursor`.\n"
        ),
        "schema": {"type": "string"},
    }
    c["parameters"]["VaccinationId"] = {
        "name": "vaccination_id", "in": "path", "required": True, "schema": {"type": "string"}
    }

    lst = p["/dogs"]["get"]
    lst["summary"] = "List dogs"
    lst["description"] = (
        "Returns dogs ordered by `created_at` ascending, one page at a time.\n"
        "Filters combine with AND.\n"
    )
    lst["parameters"] = [
        pref("Limit"),
        pref("Cursor"),
        {
            "name": "vaccinated", "in": "query", "required": False,
            "description": "Only dogs whose `vaccinated` matches.",
            "schema": {"type": "boolean"},
        },
        {
            "name": "present", "in": "query", "required": False,
            "description": "Only dogs whose `checked_in` matches.",
            "schema": {"type": "boolean"},
        },
    ]
    lst["responses"] = {"200": json_resp("A page of dogs.", sref("DogPage")), "400": rref("BadRequest")}

    vis = p["/dogs/{dog_id}/visits"]["get"]
    vis["parameters"] = [pref("Limit"), pref("Cursor")]
    vis["responses"]["200"] = json_resp("A page of the dog's visits.", sref("VisitPage"))
    vis["responses"]["400"] = rref("BadRequest")

    p["/dogs/{dog_id}/check-in"]["post"]["description"] = (
        "Starts a new visit. The request body is optional.\n\n"
        "Fails with `409` and code `already_checked_in` if the dog already has an\n"
        "open visit, and with `409` and code `vaccination_missing` if the dog is not\n"
        "fully vaccinated. For `vaccination_missing`, `details.missing` lists the\n"
        "vaccine types that are absent or expired, in the order `rabies`, `dhpp`,\n"
        "`bordetella`.\n"
    )

    p["/dogs/{dog_id}/vaccinations"] = {
        "parameters": [pref("DogId")],
        "get": {
            "tags": ["vaccinations"],
            "operationId": "listDogVaccinations",
            "summary": "List a dog's vaccinations",
            "description": "All records, expired ones included, ordered by `administered_on` descending.",
            "responses": {
                "200": json_resp("The dog's vaccinations.", {"type": "array", "items": sref("Vaccination")}),
                "404": rref("NotFound"),
            },
        },
        "post": {
            "tags": ["vaccinations"],
            "operationId": "addDogVaccination",
            "summary": "Record a vaccination",
            "description": "`expires_on` must be after `administered_on`.",
            "requestBody": json_body(sref("VaccinationInput")),
            "responses": {
                "201": json_resp("The recorded vaccination.", sref("Vaccination")),
                "400": rref("BadRequest"),
                "404": rref("NotFound"),
            },
        },
    }
    p["/dogs/{dog_id}/vaccinations/{vaccination_id}"] = {
        "parameters": [pref("DogId"), pref("VaccinationId")],
        "delete": {
            "tags": ["vaccinations"],
            "operationId": "deleteDogVaccination",
            "summary": "Delete a vaccination record",
            "description": "Deleting a record does not affect a visit that is already open.",
            "responses": {"204": {"description": "The record was deleted."}, "404": rref("NotFound")},
        },
    }

    sch["VaccineType"] = {"type": "string", "enum": list(DOG_VACCINES)}
    sch["VaccinationInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["type", "administered_on", "expires_on"],
        "properties": {
            "type": sref("VaccineType"),
            "administered_on": {"type": "string", "format": "date"},
            "expires_on": {"type": "string", "format": "date"},
        },
    }
    sch["Vaccination"] = {
        "type": "object",
        "required": ["id", "dog_id", "type", "administered_on", "expires_on", "created_at"],
        "properties": {
            "id": {"type": "string", "readOnly": True},
            "dog_id": {"type": "string", "readOnly": True},
            "type": sref("VaccineType"),
            "administered_on": {"type": "string", "format": "date"},
            "expires_on": {"type": "string", "format": "date"},
            "created_at": {"type": "string", "format": "date-time", "readOnly": True},
        },
    }
    sch["Dog"]["required"].insert(sch["Dog"]["required"].index("checked_in"), "vaccinated")
    sch["Dog"]["properties"] = _insert_before(
        sch["Dog"]["properties"], "checked_in",
        "vaccinated",
        {
            "type": "boolean",
            "readOnly": True,
            "description": "True when the dog is fully vaccinated as of today (UTC).",
        },
    )
    sch["DogPage"] = page_of("Dog")
    sch["VisitPage"] = page_of("Visit")
    sch["Error"]["properties"]["details"] = {
        "type": "object",
        "description": "Extra, code-specific information. Absent when there is none.",
        "additionalProperties": True,
    }
    error_codes(s, "vaccination_missing", "invalid_cursor")
    return s


def _insert_before(props, before, key, value):
    out = {}
    for k, v in props.items():
        if k == before:
            out[key] = value
        out[k] = v
    if key not in out:
        out[key] = value
    return out


def _insert_after(props, after, key, value):
    out = {}
    for k, v in props.items():
        out[k] = v
        if k == after:
            out[key] = value
    if key not in out:
        out[key] = value
    return out


# --------------------------------------------------------------------------
# 1.1.1: weight_kg (a field added in a patch)


def v1_1_1(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "1.1.1"
    sch = s["components"]["schemas"]
    sch["DogInput"]["properties"] = _insert_after(
        sch["DogInput"]["properties"], "neutered", "weight_kg",
        nullable("number", exclusiveMinimum=0, maximum=120, description="Body weight in kilograms."),
    )
    sch["Dog"]["properties"] = _insert_after(
        sch["Dog"]["properties"], "neutered", "weight_kg",
        nullable(
            "number",
            description=(
                "Body weight in kilograms, rounded to one decimal place (half away\n"
                "from zero). `null` when unknown.\n"
            ),
        ),
    )
    sch["Dog"]["required"].insert(sch["Dog"]["required"].index("owner"), "weight_kg")
    return s


# --------------------------------------------------------------------------
# 1.2.0: rooms and cages


def v1_2_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "1.2.0"
    s["info"]["description"] += (
        "\nFrom 1.2.0 the daycare is divided into rooms, each holding numbered\n"
        "cages. Every checked-in dog occupies exactly one cage, and a cage holds at\n"
        "most one dog.\n\n"
        "Cage sizes and what fits in them:\n\n"
        "| size | fits dogs with `weight_kg` |\n"
        "|------|----------------------------|\n"
        "| `small` | up to and including 10 |\n"
        "| `medium` | up to and including 25 |\n"
        "| `large` | any weight, and dogs whose weight is unknown |\n\n"
        "A larger cage always fits a smaller dog. Placement is checked only at\n"
        "check-in and when moving a dog: changing a checked-in dog's weight does not\n"
        "move it.\n"
    )
    s["tags"].append({"name": "rooms", "description": "Rooms, cages and who is where."})
    p = s["paths"]
    c = s["components"]
    sch = c["schemas"]
    c["parameters"]["RoomId"] = {"name": "room_id", "in": "path", "required": True, "schema": {"type": "string"}}

    p["/dogs/{dog_id}/check-in"]["post"]["description"] = (
        "Starts a new visit and places the dog in a cage. The request body is\n"
        "optional.\n\n"
        "Placement:\n\n"
        "- `cage_id` given: that cage is used. If `room_id` is also given the cage\n"
        "  must be in that room.\n"
        "- only `room_id` given: a cage in that room is chosen automatically.\n"
        "- neither given: a cage in any room is chosen automatically.\n\n"
        "Automatic choice picks, among free cages the dog fits in, the smallest\n"
        "size, then the room created earliest, then the lowest cage number.\n\n"
        "Errors, checked in this order:\n\n"
        "| status | code | when |\n"
        "|--------|------|------|\n"
        "| `404` | `not_found` | the dog does not exist |\n"
        "| `400` | `invalid_placement` | `room_id` or `cage_id` does not exist, or the cage is not in `room_id` |\n"
        "| `409` | `already_checked_in` | the dog has an open visit |\n"
        "| `409` | `vaccination_missing` | the dog is not fully vaccinated |\n"
        "| `409` | `cage_occupied` | the requested cage holds another dog |\n"
        "| `409` | `cage_too_small` | the dog does not fit the requested cage |\n"
        "| `409` | `room_full` | no free cage in `room_id` fits the dog |\n"
        "| `409` | `no_cage_available` | no free cage anywhere fits the dog |\n"
    )
    sch["CheckInInput"]["properties"]["room_id"] = nullable("string")
    sch["CheckInInput"]["properties"]["cage_id"] = nullable("string")

    p["/dogs/{dog_id}/move"] = {
        "parameters": [pref("DogId")],
        "post": {
            "tags": ["rooms"],
            "operationId": "moveDog",
            "summary": "Move a checked-in dog to another cage",
            "description": (
                "Moves the dog to `cage_id`. The visit stays open and its `cage_id` and\n"
                "`room_id` are updated. Moving a dog to the cage it is already in\n"
                "succeeds and changes nothing.\n\n"
                "Errors: `404 not_found`, `400 invalid_placement`, `409 not_checked_in`,\n"
                "`409 cage_occupied`, `409 cage_too_small`, checked in that order.\n"
            ),
            "requestBody": json_body(sref("MoveInput")),
            "responses": {
                "200": json_resp("The open visit, after the move.", sref("Visit")),
                "400": rref("BadRequest"),
                "404": rref("NotFound"),
                "409": rref("Conflict"),
            },
        },
    }
    p["/dogs/{dog_id}/location"] = {
        "parameters": [pref("DogId")],
        "get": {
            "tags": ["rooms"],
            "operationId": "getDogLocation",
            "summary": "Where is this dog right now?",
            "description": (
                "Returns the room and cage of a checked-in dog. A dog that is not\n"
                "checked in has no location: this returns `404` with code\n"
                "`not_checked_in`, which is distinct from `not_found` (no such dog).\n"
            ),
            "responses": {
                "200": json_resp("The dog's location.", sref("Location")),
                "404": rref("NotFound"),
            },
        },
    }
    p["/rooms"] = {
        "get": {
            "tags": ["rooms"],
            "operationId": "listRooms",
            "summary": "List rooms",
            "description": "All rooms, ordered by `created_at` ascending. Not paginated.",
            "responses": {"200": json_resp("All rooms.", {"type": "array", "items": sref("RoomSummary")})},
        },
        "post": {
            "tags": ["rooms"],
            "operationId": "createRoom",
            "summary": "Create a room and its cages",
            "description": (
                "Cages are numbered from 1 in the order given. Room names must be\n"
                "unique (case-insensitive); a duplicate gives `409 room_name_taken`.\n"
            ),
            "requestBody": json_body(sref("RoomInput")),
            "responses": {
                "201": json_resp(
                    "The new room.",
                    sref("Room"),
                    headers={
                        "Location": {
                            "description": "URL of the new room, `/rooms/{room_id}`.",
                            "schema": {"type": "string"},
                        }
                    },
                ),
                "400": rref("BadRequest"),
                "409": rref("Conflict"),
            },
        },
    }
    p["/rooms/{room_id}"] = {
        "parameters": [pref("RoomId")],
        "get": {
            "tags": ["rooms"],
            "operationId": "getRoom",
            "summary": "Get a room with its cages and occupants",
            "responses": {"200": json_resp("The room.", sref("Room")), "404": rref("NotFound")},
        },
        "delete": {
            "tags": ["rooms"],
            "operationId": "deleteRoom",
            "summary": "Delete a room and its cages",
            "description": "Fails with `409 room_occupied` while any cage in the room holds a dog.",
            "responses": {
                "204": {"description": "The room was deleted."},
                "404": rref("NotFound"),
                "409": rref("Conflict"),
            },
        },
    }

    c["responses"]["NotFound"]["description"] = "The resource does not exist."
    sch["CageSize"] = {"type": "string", "enum": ["small", "medium", "large"]}
    sch["RoomInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["name", "cages"],
        "properties": {
            "name": {"type": "string", "minLength": 1, "maxLength": 100},
            "cages": {
                "type": "array",
                "minItems": 1,
                "maxItems": 200,
                "items": {
                    "type": "object",
                    "additionalProperties": False,
                    "required": ["size"],
                    "properties": {"size": sref("CageSize")},
                },
            },
        },
    }
    sch["Cage"] = {
        "type": "object",
        "required": ["id", "number", "size", "dog_id"],
        "properties": {
            "id": {"type": "string", "readOnly": True},
            "number": {"type": "integer", "minimum": 1},
            "size": sref("CageSize"),
            "dog_id": nullable("string", description="The dog in the cage, or `null` if free."),
        },
    }
    sch["RoomSummary"] = {
        "type": "object",
        "required": ["id", "name", "cage_count", "free_cage_count", "created_at"],
        "properties": {
            "id": {"type": "string", "readOnly": True},
            "name": {"type": "string"},
            "cage_count": {"type": "integer"},
            "free_cage_count": {"type": "integer"},
            "created_at": {"type": "string", "format": "date-time", "readOnly": True},
        },
    }
    sch["Room"] = {
        "type": "object",
        "required": ["id", "name", "cages", "created_at"],
        "properties": {
            "id": {"type": "string", "readOnly": True},
            "name": {"type": "string"},
            "cages": {
                "type": "array",
                "items": sref("Cage"),
                "description": "Ordered by `number` ascending.",
            },
            "created_at": {"type": "string", "format": "date-time", "readOnly": True},
        },
    }
    sch["MoveInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["cage_id"],
        "properties": {"cage_id": {"type": "string"}},
    }
    sch["Location"] = {
        "type": "object",
        "required": ["dog_id", "room_id", "room_name", "cage_id", "cage_number"],
        "properties": {
            "dog_id": {"type": "string"},
            "room_id": {"type": "string"},
            "room_name": {"type": "string"},
            "cage_id": {"type": "string"},
            "cage_number": {"type": "integer"},
        },
    }
    v = sch["Visit"]
    v["required"] += ["room_id", "cage_id"]
    v["properties"]["room_id"] = nullable("string", description="Current room while open; the last room once closed.")
    v["properties"]["cage_id"] = nullable("string", description="Current cage while open; the last cage once closed.")
    error_codes(
        s, "invalid_placement", "cage_occupied", "cage_too_small", "room_full",
        "no_cage_available", "room_name_taken", "room_occupied",
    )
    return s


# --------------------------------------------------------------------------
# 1.3.0: "clean" weight string

WEIGHT_PATTERN = r"^[0-9]+(\.[0-9]+)? ?(kg|lb|lbs)$"


def v1_3_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "1.3.0"
    p = s["paths"]
    sch = s["components"]["schemas"]
    weight_rules = (
        "Weight can be given as `weight_kg` (number), as `weight` (string), or\n"
        "both:\n\n"
        "- `weight` is a number followed by `kg`, `lb` or `lbs`, with at most one\n"
        "  space between, e.g. `\"12.5kg\"`, `\"27 lb\"`. 1 lb = 0.45359237 kg.\n"
        "- When both are given they must agree after converting `weight` to kg and\n"
        "  rounding both to one decimal place; otherwise the request fails with\n"
        "  `422` and code `weight_mismatch`.\n"
        "- When neither is given the weight is cleared (as with any omitted field).\n"
        "- The stored weight is the kg value. Responses always show both fields:\n"
        "  `weight_kg` rounded to one decimal and `weight` as that same value\n"
        "  followed by `kg` with exactly one decimal and no space, e.g. `\"12.0kg\"`.\n"
        "  A weight entered in pounds is therefore never echoed back in pounds.\n"
    )
    for op in (p["/dogs"]["post"], p["/dogs/{dog_id}"]["put"]):
        op["description"] = (op.get("description", "") + "\n" + weight_rules).lstrip("\n")
        op["responses"]["422"] = rref("Unprocessable")
    s["components"]["responses"]["Unprocessable"] = {
        "description": "The request is well-formed but its values contradict each other.",
        "content": {
            "application/json": {
                "schema": sref("Error"),
                "example": {
                    "error": "weight_mismatch",
                    "message": "weight 27 lb (12.2 kg) does not match weight_kg 12.5",
                },
            }
        },
    }
    sch["DogInput"]["properties"] = _insert_after(
        sch["DogInput"]["properties"], "weight_kg", "weight",
        nullable(
            "string",
            pattern=WEIGHT_PATTERN,
            examples=["12.5kg", "27 lb"],
            description="Body weight with unit. Converted value must be within the `weight_kg` bounds.",
        ),
    )
    sch["Dog"]["properties"] = _insert_after(
        sch["Dog"]["properties"], "weight_kg", "weight",
        nullable("string", examples=["12.5kg"], description="`weight_kg` formatted as `<value>kg` with one decimal."),
    )
    sch["Dog"]["required"].insert(sch["Dog"]["required"].index("weight_kg") + 1, "weight")
    error_codes(s, "weight_mismatch")
    return s


# --------------------------------------------------------------------------
# 1.4.0: heat


def v1_4_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "1.4.0"
    s["info"]["description"] += (
        "\nFrom 1.4.0 the daycare tracks which female dogs are in heat. A dog in\n"
        "heat may not share a room with an intact (not neutered) male, in either\n"
        "direction: a female in heat cannot be placed in a room holding an intact\n"
        "male, and an intact male cannot be placed in a room holding a female in\n"
        "heat. Automatic placement skips rooms that would break this rule.\n"
    )
    p = s["paths"]
    sch = s["components"]["schemas"]

    heat_rules = (
        "`in_heat` rules: for males it must be omitted or `null`. For females it\n"
        "defaults to `false`, and may be `true` only if `neutered` is `false`.\n"
        "Violations are `400 validation_failed`. Setting `in_heat` to `true` on a\n"
        "checked-in dog whose room holds an intact male fails with `409\n"
        "heat_conflict`; move one of the dogs first.\n"
    )
    for op in (p["/dogs"]["post"], p["/dogs/{dog_id}"]["put"]):
        op["description"] += "\n" + heat_rules
    p["/dogs/{dog_id}"]["put"]["responses"]["409"] = rref("Conflict")

    p["/dogs/{dog_id}/heat"] = {
        "parameters": [pref("DogId")],
        "put": {
            "tags": ["dogs"],
            "operationId": "setDogHeat",
            "summary": "Set whether a female dog is in heat",
            "description": (
                "Shortcut for the front desk so staff need not send the whole dog.\n"
                "Same rules as `in_heat` on `PUT /dogs/{dog_id}`, except that calling it\n"
                "for a male dog fails with `409` and code `not_applicable` instead of `400`.\n"
            ),
            "requestBody": json_body(sref("HeatInput")),
            "responses": {
                "200": json_resp("The updated dog.", sref("Dog")),
                "400": rref("BadRequest"),
                "404": rref("NotFound"),
                "409": rref("Conflict"),
            },
        },
    }
    ci = p["/dogs/{dog_id}/check-in"]["post"]
    ci["description"] = ci["description"].replace(
        "| `409` | `cage_too_small` | the dog does not fit the requested cage |\n",
        "| `409` | `cage_too_small` | the dog does not fit the requested cage |\n"
        "| `409` | `heat_conflict` | the requested cage's room breaks the heat rule |\n",
    )
    mv = p["/dogs/{dog_id}/move"]["post"]
    mv["description"] = mv["description"].replace(
        "`409 cage_occupied`, `409 cage_too_small`, checked in that order.",
        "`409 cage_occupied`, `409 cage_too_small`, `409 heat_conflict`, checked\nin that order. A dog in its own room is not in conflict with itself.",
    )
    p["/dogs"]["get"]["parameters"].append(
        {
            "name": "in_heat", "in": "query", "required": False,
            "description": "Only dogs whose `in_heat` matches. Males never match.",
            "schema": {"type": "boolean"},
        }
    )
    sch["HeatInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["in_heat"],
        "properties": {"in_heat": {"type": "boolean"}},
    }
    sch["DogInput"]["properties"] = _insert_after(
        sch["DogInput"]["properties"], "neutered", "in_heat", nullable("boolean")
    )
    sch["Dog"]["properties"] = _insert_after(
        sch["Dog"]["properties"], "neutered", "in_heat",
        nullable("boolean", description="Always `null` for males; `true` or `false` for females."),
    )
    sch["Dog"]["required"].insert(sch["Dog"]["required"].index("neutered") + 1, "in_heat")
    error_codes(s, "heat_conflict", "not_applicable")
    return s


# --------------------------------------------------------------------------
# 2.0.0: cats. /dogs -> /animals, problem+json


CAT_VACCINES = ["rabies", "fvrcp"]


def v2_0_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "2.0.0"
    s["info"]["summary"] = "Manage the dogs and cats at a daycare and where they are."
    s["info"]["description"] = (
        "The Kennel API keeps the register of animals known to the daycare (dogs\n"
        "and, from 2.0.0, cats), tracks when each is checked in and out, and where\n"
        "in the building it is.\n\n"
        "**Vaccination.** An animal must be fully vaccinated to be checked in. That\n"
        "means one record with `expires_on` today (UTC) or later for each required\n"
        "type: dogs need `rabies`, `dhpp` and `bordetella`; cats need `rabies` and\n"
        "`fvrcp`.\n\n"
        "**Rooms and cages.** Every checked-in animal occupies exactly one cage,\n"
        "and a cage holds at most one animal. A cage has a size and a `species`\n"
        "restriction (`dog`, `cat` or `any`).\n\n"
        "| size | fits animals with `weight_kg` |\n"
        "|------|-------------------------------|\n"
        "| `small` | up to and including 10 |\n"
        "| `medium` | up to and including 25 |\n"
        "| `large` | any weight, and animals whose weight is unknown |\n\n"
        "**Heat.** Applies to dogs only. A dog in heat may not share a room with an\n"
        "intact male dog, in either direction.\n\n"
        "Placement is checked only at check-in and when moving an animal.\n\n"
        "**Errors** use `application/problem+json` (RFC 9457). The `code` member\n"
        "carries the same machine-readable codes as 1.x did in `error`.\n"
    )
    s["tags"] = [
        {"name": "health", "description": "Service readiness."},
        {"name": "animals", "description": "The register of dogs and cats."},
        {"name": "visits", "description": "Check-in, check-out and visit history."},
        {"name": "vaccinations", "description": "Vaccination records per animal."},
        {"name": "rooms", "description": "Rooms, cages and who is where."},
    ]
    old = s["paths"]
    c = s["components"]
    sch = c["schemas"]

    # rename paths /dogs -> /animals
    new_paths = {}
    for path, item in old.items():
        new_path = path.replace("/dogs", "/animals").replace("{dog_id}", "{animal_id}")
        item = copy.deepcopy(item)
        if "parameters" in item:
            item["parameters"] = [
                pref("AnimalId") if prm == pref("DogId") else prm for prm in item["parameters"]
            ]
        for method, op in item.items():
            if method == "parameters":
                continue
            op["tags"] = ["animals" if t == "dogs" else t for t in op["tags"]]
            op["operationId"] = (
                op["operationId"].replace("Dogs", "Animals").replace("Dog", "Animal")
            )
            for k in ("summary", "description"):
                if k in op:
                    op[k] = (
                        op[k].replace("/dogs/{dog_id}", "/animals/{animal_id}")
                        .replace("dogs", "animals").replace("dog", "animal")
                        .replace("Dogs", "Animals").replace("Dog", "Animal")
                        .replace("a animal", "an animal").replace("A animal", "An animal")
                        .replace("checked-in animal whose room holds an intact male",
                                 "checked-in dog whose room holds an intact male dog")
                    )
        new_paths[new_path] = item
    s["paths"] = new_paths
    p = s["paths"]

    del c["parameters"]["DogId"]
    c["parameters"]["AnimalId"] = {"name": "animal_id", "in": "path", "required": True, "schema": {"type": "string"}}

    lst = p["/animals"]["get"]
    lst["description"] = (
        "Returns animals ordered by `created_at` ascending, one page at a time.\n"
        "Filters combine with AND.\n"
    )
    lst["parameters"].insert(
        2,
        {
            "name": "species", "in": "query", "required": False,
            "schema": sref("Species"),
        },
    )
    for prm in lst["parameters"]:
        if prm.get("name") == "in_heat":
            prm["description"] = "Only dogs whose `in_heat` matches. Cats and male dogs never match."
        if prm.get("name") == "present":
            prm["description"] = "Only animals whose `checked_in` matches."
        if prm.get("name") == "vaccinated":
            prm["description"] = "Only animals whose `vaccinated` matches."
    lst["responses"]["200"] = json_resp("A page of animals.", sref("AnimalPage"))
    p["/animals"]["post"]["summary"] = "Register an animal"
    p["/animals"]["post"]["requestBody"] = json_body(sref("AnimalInput"))
    p["/animals"]["post"]["responses"]["201"] = json_resp(
        "The animal was registered.",
        sref("Animal"),
        headers={
            "Location": {
                "description": "URL of the new animal, `/animals/{animal_id}`.",
                "schema": {"type": "string"},
            }
        },
    )
    put = p["/animals/{animal_id}"]["put"]
    put["requestBody"] = json_body(sref("AnimalInput"))
    put["description"] = put["description"].replace(
        "Read-only fields in the body are ignored.",
        "Read-only fields in the body are ignored. `species` cannot change: a\n"
        "different `species` fails with `409` and code `species_immutable`.",
    )
    put["description"] = put["description"].replace("for males", "for male dogs").replace(
        "For females", "For female dogs"
    ) + "\nCats have no `in_heat` field; sending it for a cat is `400 validation_failed`.\n"
    p["/animals"]["post"]["description"] = p["/animals"]["post"]["description"].replace(
        "for males", "for male dogs"
    ).replace("For females", "For female dogs") + (
        "\nCats have no `in_heat` field; sending it for a cat is `400 validation_failed`.\n"
    )
    for code in ("200",):
        p["/animals/{animal_id}"]["get"]["responses"][code] = json_resp("The animal.", sref("Animal"))
        put["responses"][code] = json_resp("The updated animal.", sref("Animal"))
    p["/animals/{animal_id}/heat"]["put"]["summary"] = "Set whether a female dog is in heat"
    p["/animals/{animal_id}/heat"]["put"]["description"] = (
        "Shortcut for the front desk. Same rules as `in_heat` on\n"
        "`PUT /animals/{animal_id}`, except that calling it for a male dog or for a\n"
        "cat fails with `409` and code `not_applicable` instead of `400`.\n"
    )
    p["/animals/{animal_id}/heat"]["put"]["responses"]["200"] = json_resp("The updated dog.", sref("Animal"))
    p["/animals/{animal_id}/vaccinations"]["post"]["description"] = (
        "`expires_on` must be after `administered_on`. The `type` must be one the\n"
        "animal's species uses (dogs: `rabies`, `dhpp`, `bordetella`; cats:\n"
        "`rabies`, `fvrcp`); any other is `400 validation_failed`.\n"
    )
    ci = p["/animals/{animal_id}/check-in"]["post"]
    ci["description"] = (
        ci["description"]
        .replace(
            "`details.missing` lists the\nvaccine types that are absent or expired, in the order `rabies`, `dhpp`,\n`bordetella`.",
            "`missing` lists the vaccine\ntypes that are absent or expired, in the order given in the API description.",
        )
        .replace("the animal does not fit the requested cage", "the animal does not fit the requested cage's size")
        .replace(
            "| `409` | `cage_too_small` |",
            "| `409` | `cage_wrong_species` | the requested cage is restricted to the other species |\n| `409` | `cage_too_small` |",
        )
        .replace("among free cages the animal fits in", "among free cages the animal fits in (size and species)")
    )
    mv = p["/animals/{animal_id}/move"]["post"]
    mv["description"] = mv["description"].replace(
        "`409 cage_too_small`", "`409 cage_wrong_species`, `409 cage_too_small`"
    )
    loc = p["/animals/{animal_id}/location"]["get"]
    loc["summary"] = "Where is this animal right now?"
    loc["description"] = (
        "Returns the room and cage of a checked-in animal. An animal that is not\n"
        "checked in has no location: this returns `409` with code `not_checked_in`.\n"
    )
    loc["responses"] = {
        "200": json_resp("The animal's location.", sref("Location")),
        "404": rref("NotFound"),
        "409": rref("Conflict"),
    }
    p["/animals/{animal_id}/visits"]["get"]["description"] = "Ordered by `checked_in_at` descending (most recent first)."
    p["/animals/{animal_id}/vaccinations"]["get"]["responses"]["200"] = json_resp(
        "The animal's vaccinations.", {"type": "array", "items": sref("Vaccination")}
    )
    p["/rooms"]["post"]["description"] = (
        "Cages are numbered from 1 in the order given. A cage's `species`\n"
        "defaults to `any`. Room names must be unique (case-insensitive); a\n"
        "duplicate gives `409 room_name_taken`.\n"
    )
    p["/rooms/{room_id}"]["delete"]["description"] = (
        "Fails with `409 room_occupied` while any cage in the room holds an animal."
    )

    # schemas
    sch["Species"] = {"type": "string", "enum": ["dog", "cat"]}
    sch["CageSpecies"] = {"type": "string", "enum": ["dog", "cat", "any"]}
    sch["VaccineType"] = {"type": "string", "enum": DOG_VACCINES + ["fvrcp"]}
    vac = sch["Vaccination"]
    vac["required"] = ["animal_id" if r == "dog_id" else r for r in vac["required"]]
    vac["properties"] = {("animal_id" if k == "dog_id" else k): v for k, v in vac["properties"].items()}
    visit = sch["Visit"]
    visit["required"] = ["animal_id" if r == "dog_id" else r for r in visit["required"]]
    visit["properties"] = {("animal_id" if k == "dog_id" else k): v for k, v in visit["properties"].items()}
    loc_s = sch["Location"]
    loc_s["required"] = ["animal_id" if r == "dog_id" else r for r in loc_s["required"]]
    loc_s["properties"] = {("animal_id" if k == "dog_id" else k): v for k, v in loc_s["properties"].items()}
    cage = sch["Cage"]
    cage["required"] = ["id", "number", "size", "species", "animal_id"]
    cage["properties"] = {
        "id": cage["properties"]["id"],
        "number": cage["properties"]["number"],
        "size": cage["properties"]["size"],
        "species": sref("CageSpecies"),
        "animal_id": nullable("string", description="The animal in the cage, or `null` if free."),
    }
    sch["RoomInput"]["properties"]["cages"]["items"]["properties"]["species"] = sref("CageSpecies")

    dog_in = sch.pop("DogInput")
    dog_out = sch.pop("Dog")
    del sch["DogPage"]

    common_in = {k: v for k, v in dog_in["properties"].items() if k != "in_heat"}
    common_in = {"species": None, **common_in}
    sch["DogInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["species"] + dog_in["required"],
        "properties": {**common_in, "species": {"type": "string", "const": "dog"}, "in_heat": nullable("boolean")},
    }
    sch["DogInput"]["properties"] = _reorder_after(sch["DogInput"]["properties"], "neutered", "in_heat")
    sch["CatInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["species"] + dog_in["required"],
        "properties": {**common_in, "species": {"type": "string", "const": "cat"}},
    }
    sch["AnimalInput"] = {
        "oneOf": [sref("DogInput"), sref("CatInput")],
        "discriminator": {
            "propertyName": "species",
            "mapping": {"dog": "#/components/schemas/DogInput", "cat": "#/components/schemas/CatInput"},
        },
    }
    out_props = dict(dog_out["properties"])
    out_props = _insert_after(out_props, "id", "species", None)
    dog_props = dict(out_props)
    dog_props["species"] = {"type": "string", "const": "dog"}
    cat_props = {k: v for k, v in out_props.items() if k != "in_heat"}
    cat_props["species"] = {"type": "string", "const": "cat"}
    dog_req = list(dog_out["required"])
    dog_req.insert(1, "species")
    cat_req = [r for r in dog_req if r != "in_heat"]
    dog_props["vaccinated"] = dict(dog_props["vaccinated"], description="True when the animal is fully vaccinated as of today (UTC).")
    cat_props["vaccinated"] = dog_props["vaccinated"]
    dog_props["checked_in"] = dict(dog_props["checked_in"], description="True while the animal has an open visit.")
    cat_props["checked_in"] = dog_props["checked_in"]
    dog_props["in_heat"] = nullable("boolean", description="`null` for males; `true` or `false` for females.")
    sch["Dog"] = {"type": "object", "required": dog_req, "properties": dog_props}
    sch["Cat"] = {"type": "object", "required": cat_req, "properties": cat_props}
    sch["Animal"] = {
        "oneOf": [sref("Dog"), sref("Cat")],
        "discriminator": {
            "propertyName": "species",
            "mapping": {"dog": "#/components/schemas/Dog", "cat": "#/components/schemas/Cat"},
        },
    }
    sch["AnimalPage"] = page_of("Animal")

    # problem+json
    old_codes = [
        "animal_checked_in" if c == "dog_checked_in" else c
        for c in sch["Error"]["properties"]["error"]["x-codes"]
    ]
    del sch["Error"]
    sch["Problem"] = {
        "type": "object",
        "required": ["type", "title", "status", "code"],
        "properties": {
            "type": {
                "type": "string",
                "format": "uri-reference",
                "description": "`urn:kennel:problem:<code>`.",
            },
            "title": {"type": "string", "description": "Short human-readable summary."},
            "status": {"type": "integer", "description": "The HTTP status code, repeated."},
            "detail": {"type": "string", "description": "Human-readable explanation of this occurrence."},
            "code": {"type": "string", "x-codes": list(old_codes)},
            "missing": {
                "type": "array",
                "items": sref("VaccineType"),
                "description": "Only for `vaccination_missing`.",
            },
            "invalid_params": {
                "type": "array",
                "description": "Only for `validation_failed`: one entry per offending field.",
                "items": {
                    "type": "object",
                    "required": ["name", "reason"],
                    "properties": {
                        "name": {"type": "string", "description": "JSON Pointer-ish path, e.g. `owner.phone`."},
                        "reason": {"type": "string"},
                    },
                },
            },
        },
    }
    for name, resp in c["responses"].items():
        ex = resp["content"]["application/json"]["example"]
        code = ex["error"]
        status = {"BadRequest": 400, "NotFound": 404, "Conflict": 409, "Unprocessable": 422}[name]
        new_ex = {
            "type": f"urn:kennel:problem:{code}",
            "title": {
                "validation_failed": "Validation failed",
                "not_found": "Not found",
                "already_checked_in": "Already checked in",
                "weight_mismatch": "Weight mismatch",
            }[code],
            "status": status,
            "detail": ex["message"].replace("dog ", "animal "),
            "code": code,
        }
        if code == "validation_failed":
            new_ex["invalid_params"] = [{"name": "name", "reason": "must not be empty"}]
        resp["content"] = {"application/problem+json": {"schema": sref("Problem"), "example": new_ex}}
    error_codes_problem(s, "cage_wrong_species", "species_immutable")
    return s


def _reorder_after(props, after, key):
    val = props.pop(key)
    return _insert_after(props, after, key, val)


def error_codes_problem(spec, *codes):
    prop = spec["components"]["schemas"]["Problem"]["properties"]["code"]
    for c in codes:
        if c not in prop["x-codes"]:
            prop["x-codes"].append(c)
    prop["description"] = "Machine-readable code. One of " + ", ".join(f"`{c}`" for c in prop["x-codes"]) + "."


# --------------------------------------------------------------------------
# 2.1.0: cats get dog_friendly


def v2_1_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "2.1.0"
    s["info"]["description"] += (
        "\n**Cats and dogs.** From 2.1.0 each cat has `dog_friendly`. A cat that is\n"
        "not dog friendly may not share a room with any dog, in either direction:\n"
        "such a cat cannot be placed in a room holding a dog, and a dog cannot be\n"
        "placed in a room holding such a cat. Automatic placement skips rooms\n"
        "that would break this rule. Violations of an explicit placement are\n"
        "`409 compatibility_conflict`.\n"
    )
    p = s["paths"]
    sch = s["components"]["schemas"]
    sch["CatInput"]["properties"]["dog_friendly"] = {
        "type": "boolean",
        "default": False,
        "description": "Defaults to `false`. Omitting it on `PUT` resets it to `false`.",
    }
    sch["Cat"]["properties"] = _insert_after(sch["Cat"]["properties"], "neutered", "dog_friendly", {"type": "boolean"})
    sch["Cat"]["required"].insert(sch["Cat"]["required"].index("neutered") + 1, "dog_friendly")
    ci = p["/animals/{animal_id}/check-in"]["post"]
    ci["description"] = ci["description"].replace(
        "| `409` | `heat_conflict` |",
        "| `409` | `compatibility_conflict` | the requested cage's room mixes dogs with a cat that is not dog friendly |\n| `409` | `heat_conflict` |",
    )
    mv = p["/animals/{animal_id}/move"]["post"]
    mv["description"] = mv["description"].replace(
        "`409 heat_conflict`", "`409 compatibility_conflict`, `409 heat_conflict`"
    )
    put = p["/animals/{animal_id}"]["put"]
    put["description"] += (
        "\nSetting a checked-in cat's `dog_friendly` to `false` while its room holds\n"
        "a dog fails with `409 compatibility_conflict`.\n"
    )
    p["/animals"]["get"]["parameters"].append(
        {
            "name": "dog_friendly", "in": "query", "required": False,
            "description": "Only cats whose `dog_friendly` matches. Dogs never match.",
            "schema": {"type": "boolean"},
        }
    )
    error_codes_problem(s, "compatibility_conflict")
    return s


# --------------------------------------------------------------------------
# 2.2.0: dogs get cat_friendly


def v2_2_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "2.2.0"
    d = s["info"]["description"]
    start = d.index("\n**Cats and dogs.**")
    s["info"]["description"] = d[:start] + (
        "\n**Cats and dogs.** Each cat has `dog_friendly` and, from 2.2.0, each dog\n"
        "has `cat_friendly`. A dog and a cat may share a room only if the dog's\n"
        "`cat_friendly` is `true` **and** the cat's `dog_friendly` is `true`. A dog\n"
        "whose `cat_friendly` is `null` (unknown) is treated as not cat friendly\n"
        "for placement. The rule applies in both directions and to every\n"
        "dog/cat pair in the room. Automatic placement skips rooms that would break\n"
        "it. Violations of an explicit placement are `409 compatibility_conflict`.\n"
    )
    p = s["paths"]
    sch = s["components"]["schemas"]
    sch["DogInput"]["properties"]["cat_friendly"] = nullable(
        "boolean",
        description=(
            "`null` means unknown. Defaults to `null` on create. Omitting it on\n"
            "`PUT` leaves the stored value unchanged (unlike every other optional\n"
            "field), because the front desk kept wiping it by accident.\n"
        ),
    )
    sch["Dog"]["properties"] = _insert_after(
        sch["Dog"]["properties"], "in_heat", "cat_friendly", nullable("boolean", description="`null` means unknown.")
    )
    sch["Dog"]["required"].insert(sch["Dog"]["required"].index("in_heat") + 1, "cat_friendly")
    ci = p["/animals/{animal_id}/check-in"]["post"]
    ci["description"] = ci["description"].replace(
        "the requested cage's room mixes dogs with a cat that is not dog friendly",
        "the requested cage's room would hold a dog and a cat that may not share a room",
    )
    put = p["/animals/{animal_id}"]["put"]
    put["description"] = put["description"].replace(
        "Setting a checked-in cat's `dog_friendly` to `false` while its room holds\n"
        "a dog fails with `409 compatibility_conflict`.\n",
        "A change to `dog_friendly` or `cat_friendly` on a checked-in animal that\n"
        "would break the rule in its current room fails with\n"
        "`409 compatibility_conflict`.\n",
    ).replace(
        "Replaces all writable fields. Omitted optional fields are cleared.",
        "Replaces all writable fields. Omitted optional fields are cleared,\nexcept a dog's `cat_friendly`, which is kept.",
    )
    p["/animals"]["get"]["parameters"].append(
        {
            "name": "cat_friendly", "in": "query", "required": False,
            "description": (
                "Only dogs whose `cat_friendly` equals the given value. Dogs with\n"
                "`null` match neither `true` nor `false`. Cats never match.\n"
            ),
            "schema": {"type": "boolean"},
        }
    )
    return s


# --------------------------------------------------------------------------
# 3.0.0: reservations replace check-in


def v3_0_0(prev):
    s = copy.deepcopy(prev)
    s["info"]["version"] = "3.0.0"
    s["info"]["summary"] = "Book dogs and cats into a daycare's rooms and cages."
    s["info"]["description"] = (
        "The Kennel API keeps the register of animals known to the daycare and\n"
        "the reservations that place them in cages on given dates. From 3.0.0\n"
        "reservations replace check-in and check-out.\n\n"
        "**Dates.** A reservation covers the nights from `start_date` (inclusive)\n"
        "to `end_date` (exclusive), so `2027-03-01` to `2027-03-03` covers the\n"
        "nights of 1 and 2 March. `end_date` must be after `start_date` and at\n"
        "most 30 nights later. Two reservations overlap when they share at least\n"
        "one night. Reservations in the past are allowed (for record keeping).\n\n"
        "**Rules.** A reservation is valid only if every rule below holds on every\n"
        "night it covers, against every other reservation for the same room on\n"
        "that night:\n\n"
        "1. *One stay at a time.* An animal has at most one reservation per night\n"
        "   (`409 overlapping_reservation`).\n"
        "2. *Vaccination.* For each vaccine type the species requires (dogs:\n"
        "   `rabies`, `dhpp`, `bordetella`; cats: `rabies`, `fvrcp`) the animal has\n"
        "   a record with `administered_on` on or before `start_date` and\n"
        "   `expires_on` on or after the last night (`end_date` minus one day)\n"
        "   (`409 vaccination_missing`, with `missing`).\n"
        "3. *One animal per cage.* (`409 cage_occupied`)\n"
        "4. *Species.* A cage restricted to one species takes only that species\n"
        "   (`409 cage_wrong_species`).\n"
        "5. *Size.* As before: `small` up to and including 10 kg, `medium` up to\n"
        "   and including 25 kg, `large` anything including unknown weight\n"
        "   (`409 cage_too_small`).\n"
        "6. *Heat.* On a night inside one of a female dog's heat periods, she may\n"
        "   not share a room with an intact male dog (`409 heat_conflict`).\n"
        "7. *Cats and dogs.* A dog and a cat may share a room only if the dog's\n"
        "   `cat_friendly` is `true` and the cat's `dog_friendly` is `true`\n"
        "   (`409 compatibility_conflict`).\n\n"
        "Rules 1 to 5 are checked first, in that order; if several of 6 and 7\n"
        "fail, `heat_conflict` wins. Rules are checked when a reservation is\n"
        "created. Later changes to an animal (weight, heat periods, vaccinations,\n"
        "friendliness) do not invalidate existing reservations.\n\n"
        "**Automatic placement.** When no `cage_id` is given, the cage is chosen\n"
        "among cages (in `room_id`, if given) that satisfy every rule for the\n"
        "whole stay: smallest size, then the room created earliest, then the\n"
        "lowest cage number. A whole stay is always in one cage. If none\n"
        "qualifies the result is `409 room_full` (with `room_id`) or\n"
        "`409 no_cage_available`.\n\n"
        "**Heat** is now recorded as periods, not a flag: `in_heat` on a dog is\n"
        "read-only and says whether today (UTC) falls inside one of its periods.\n\n"
        "**Errors** use `application/problem+json` (RFC 9457) with a `code`.\n"
    )
    s["tags"] = [
        {"name": "health", "description": "Service readiness."},
        {"name": "animals", "description": "The register of dogs and cats."},
        {"name": "vaccinations", "description": "Vaccination records per animal."},
        {"name": "heat", "description": "Heat periods for female dogs."},
        {"name": "rooms", "description": "Rooms, cages and occupancy."},
        {"name": "reservations", "description": "Bookings of animals into cages over date ranges."},
    ]
    p = s["paths"]
    c = s["components"]
    sch = c["schemas"]
    for gone in (
        "/animals/{animal_id}/check-in", "/animals/{animal_id}/check-out",
        "/animals/{animal_id}/visits", "/animals/{animal_id}/move", "/animals/{animal_id}/heat",
    ):
        del p[gone]
    for gone in ("Visit", "VisitPage", "CheckInInput", "MoveInput", "HeatInput"):
        del sch[gone]

    date_param = {
        "name": "date", "in": "query", "required": False,
        "description": "The night to look at. Defaults to today (UTC).",
        "schema": {"type": "string", "format": "date"},
    }
    c["parameters"]["ReservationId"] = {
        "name": "reservation_id", "in": "path", "required": True, "schema": {"type": "string"}
    }
    c["parameters"]["HeatPeriodId"] = {
        "name": "heat_period_id", "in": "path", "required": True, "schema": {"type": "string"}
    }

    lst = p["/animals"]["get"]
    lst["parameters"] = [
        prm for prm in lst["parameters"] if prm.get("name") != "present"
    ]
    for prm in lst["parameters"]:
        if prm.get("name") == "in_heat":
            prm["description"] = "Only dogs whose `in_heat` (today) matches. Cats and male dogs never match."
    p["/animals"]["post"]["description"] = (
        "Female dogs may be given heat periods afterwards. Cats and male dogs\n"
        "have no `in_heat`.\n\nWeight: as in 1.3.0. `weight_kg`, `weight`, or both;\n"
        "both must agree to one decimal or the request fails with\n`422 weight_mismatch`.\n"
    )
    put = p["/animals/{animal_id}"]["put"]
    put["description"] = (
        "Replaces all writable fields. Omitted optional fields are cleared,\n"
        "except a dog's `cat_friendly`, which is kept. Read-only fields in the\n"
        "body are ignored. `species` cannot change (`409 species_immutable`).\n"
        "Existing reservations are not re-validated.\n"
    )
    put["responses"].pop("409", None)
    put["responses"]["409"] = rref("Conflict")
    p["/animals/{animal_id}"]["delete"]["description"] = (
        "An animal with any reservation (past or future) cannot be deleted\n"
        "(`409 has_reservations`). Cancel its reservations first.\n"
    )
    loc = p["/animals/{animal_id}/location"]["get"]
    loc["summary"] = "Where is this animal on a given night?"
    loc["description"] = (
        "Returns the room and cage from the animal's reservation covering\n"
        "`date`. With no such reservation this is `409 not_booked`.\n"
    )
    loc["parameters"] = [date_param]
    sch["Location"]["required"].append("reservation_id")
    sch["Location"]["properties"]["reservation_id"] = {"type": "string"}

    p["/animals/{animal_id}/heat-periods"] = {
        "parameters": [pref("AnimalId")],
        "get": {
            "tags": ["heat"],
            "operationId": "listHeatPeriods",
            "summary": "List a female dog's heat periods",
            "description": "Ordered by `start_date` ascending. Empty for cats and male dogs.",
            "responses": {
                "200": json_resp("The heat periods.", {"type": "array", "items": sref("HeatPeriod")}),
                "404": rref("NotFound"),
            },
        },
        "post": {
            "tags": ["heat"],
            "operationId": "addHeatPeriod",
            "summary": "Record a heat period",
            "description": (
                "Same date semantics as reservations (`end_date` exclusive). Only for\n"
                "female dogs that are not neutered, otherwise `409 not_applicable`.\n"
                "Periods for the same dog may not overlap (`409 overlapping_heat_period`).\n"
                "Existing reservations are not re-validated.\n"
            ),
            "requestBody": json_body(sref("DateRange")),
            "responses": {
                "201": json_resp("The recorded period.", sref("HeatPeriod")),
                "400": rref("BadRequest"),
                "404": rref("NotFound"),
                "409": rref("Conflict"),
            },
        },
    }
    p["/animals/{animal_id}/heat-periods/{heat_period_id}"] = {
        "parameters": [pref("AnimalId"), pref("HeatPeriodId")],
        "delete": {
            "tags": ["heat"],
            "operationId": "deleteHeatPeriod",
            "summary": "Delete a heat period",
            "responses": {"204": {"description": "Deleted."}, "404": rref("NotFound")},
        },
    }

    p["/rooms/{room_id}"]["get"]["summary"] = "Get a room with its cages and occupants on a night"
    p["/rooms/{room_id}"]["get"]["parameters"] = [date_param]
    p["/rooms/{room_id}"]["delete"]["description"] = (
        "Fails with `409 room_has_reservations` while any reservation (past or\n"
        "future) uses a cage in the room.\n"
    )
    p["/rooms"]["get"]["parameters"] = [date_param]
    p["/rooms"]["get"]["description"] = (
        "All rooms, ordered by `created_at` ascending. Not paginated.\n"
        "`free_cage_count` is for the night given by `date`.\n"
    )

    p["/reservations"] = {
        "get": {
            "tags": ["reservations"],
            "operationId": "listReservations",
            "summary": "List reservations",
            "description": (
                "Ordered by `start_date` ascending, then `created_at` ascending.\n"
                "Filters combine with AND.\n"
            ),
            "parameters": [
                pref("Limit"),
                pref("Cursor"),
                {"name": "animal_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "room_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {
                    "name": "date", "in": "query", "required": False,
                    "description": "Only reservations covering this night.",
                    "schema": {"type": "string", "format": "date"},
                },
            ],
            "responses": {"200": json_resp("A page of reservations.", sref("ReservationPage")), "400": rref("BadRequest")},
        },
        "post": {
            "tags": ["reservations"],
            "operationId": "createReservation",
            "summary": "Book an animal into a cage for a date range",
            "description": (
                "See the API description for the rules and automatic placement.\n"
                "`400 invalid_placement` if `room_id` or `cage_id` does not exist or the\n"
                "cage is not in `room_id`; `404 not_found` if the animal does not exist.\n"
            ),
            "requestBody": json_body(sref("ReservationInput")),
            "responses": {
                "201": json_resp(
                    "The reservation.",
                    sref("Reservation"),
                    headers={
                        "Location": {
                            "description": "`/reservations/{reservation_id}`.",
                            "schema": {"type": "string"},
                        }
                    },
                ),
                "400": rref("BadRequest"),
                "404": rref("NotFound"),
                "409": rref("Conflict"),
            },
        },
    }
    p["/reservations/{reservation_id}"] = {
        "parameters": [pref("ReservationId")],
        "get": {
            "tags": ["reservations"],
            "operationId": "getReservation",
            "summary": "Get a reservation",
            "responses": {"200": json_resp("The reservation.", sref("Reservation")), "404": rref("NotFound")},
        },
        "delete": {
            "tags": ["reservations"],
            "operationId": "cancelReservation",
            "summary": "Cancel a reservation",
            "description": "Removes the reservation entirely, whatever its dates.",
            "responses": {"204": {"description": "Cancelled."}, "404": rref("NotFound")},
        },
    }

    # schemas
    for name in ("DogInput",):
        sch[name]["properties"].pop("in_heat")
    sch["Dog"]["properties"]["in_heat"] = nullable(
        "boolean",
        readOnly=True,
        description="`null` for males; for females, whether today (UTC) is inside a heat period.",
    )
    for name in ("Dog", "Cat"):
        sch[name]["required"].remove("checked_in")
        sch[name]["properties"].pop("checked_in")
    cage = sch["Cage"]
    cage["properties"]["animal_id"] = nullable(
        "string", description="The animal booked into the cage on the requested night, or `null`."
    )
    cage["required"].append("reservation_id")
    cage["properties"]["reservation_id"] = nullable("string")
    sch["DateRange"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["start_date", "end_date"],
        "properties": {
            "start_date": {"type": "string", "format": "date"},
            "end_date": {"type": "string", "format": "date", "description": "Exclusive."},
        },
    }
    sch["HeatPeriod"] = {
        "type": "object",
        "required": ["id", "animal_id", "start_date", "end_date"],
        "properties": {
            "id": {"type": "string", "readOnly": True},
            "animal_id": {"type": "string", "readOnly": True},
            "start_date": {"type": "string", "format": "date"},
            "end_date": {"type": "string", "format": "date"},
        },
    }
    sch["ReservationInput"] = {
        "type": "object",
        "additionalProperties": False,
        "required": ["animal_id", "start_date", "end_date"],
        "properties": {
            "animal_id": {"type": "string"},
            "start_date": {"type": "string", "format": "date"},
            "end_date": {"type": "string", "format": "date", "description": "Exclusive."},
            "room_id": nullable("string"),
            "cage_id": nullable("string"),
            "dropped_off_by": nullable("string", maxLength=200),
        },
    }
    sch["Reservation"] = {
        "type": "object",
        "required": [
            "id", "animal_id", "start_date", "end_date", "nights",
            "room_id", "cage_id", "dropped_off_by", "created_at",
        ],
        "properties": {
            "id": {"type": "string", "readOnly": True},
            "animal_id": {"type": "string"},
            "start_date": {"type": "string", "format": "date"},
            "end_date": {"type": "string", "format": "date"},
            "nights": {"type": "integer", "minimum": 1, "maximum": 30},
            "room_id": {"type": "string"},
            "cage_id": {"type": "string"},
            "dropped_off_by": nullable("string"),
            "created_at": {"type": "string", "format": "date-time", "readOnly": True},
        },
    }
    sch["ReservationPage"] = page_of("Reservation")
    codes = sch["Problem"]["properties"]["code"]["x-codes"]
    for gone in ("already_checked_in", "not_checked_in", "animal_checked_in", "room_occupied"):
        codes.remove(gone)
    c["responses"]["Conflict"]["content"]["application/problem+json"]["example"] = {
        "type": "urn:kennel:problem:overlapping_reservation",
        "title": "Overlapping reservation",
        "status": 409,
        "detail": "animal 3f2a already has a reservation on 2027-03-02",
        "code": "overlapping_reservation",
    }
    error_codes_problem(
        s, "overlapping_reservation", "not_booked", "has_reservations",
        "room_has_reservations", "overlapping_heat_period",
    )
    return s


# --------------------------------------------------------------------------
# output


class _Dumper(yaml.SafeDumper):
    pass


def _str_repr(dumper, data):
    if "\n" in data:
        return dumper.represent_scalar("tag:yaml.org,2002:str", data, style="|")
    return dumper.represent_scalar("tag:yaml.org,2002:str", data)


_Dumper.add_representer(str, _str_repr)
_Dumper.ignore_aliases = lambda *a: True


def _strip_private(obj):
    if isinstance(obj, dict):
        return {k: _strip_private(v) for k, v in obj.items() if not k.startswith("x-")}
    if isinstance(obj, list):
        return [_strip_private(v) for v in obj]
    return obj


def main():
    versions = []
    s = v1_0_0()
    versions.append(s)
    for fn in (v1_1_0, v1_1_1, v1_2_0, v1_3_0, v1_4_0, v2_0_0, v2_1_0, v2_2_0, v3_0_0):
        s = fn(s)
        versions.append(s)
    for spec in versions:
        if "Error" in spec["components"]["schemas"]:
            error_codes(spec)
        else:
            error_codes_problem(spec)
        out = ROOT / "specs" / spec["info"]["version"] / "openapi.yaml"
        out.parent.mkdir(parents=True, exist_ok=True)
        text = yaml.dump(_strip_private(spec), Dumper=_Dumper, sort_keys=False, width=100, allow_unicode=True)
        out.write_text(text)
        print("wrote", out.relative_to(ROOT))


if __name__ == "__main__":
    main()
