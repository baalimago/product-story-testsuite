# What the product owner said

Shown on the website's story track only. The agent never sees these lines:
it gets each release's CHANGES.md, which this file must not change the
meaning of. One "## version" per release, one paragraph each. A "> " line
is the release's quip, a few words shown under it on the track.

## 1.0.0

> Just a dog register.

Great news, we won the kennel account! They need a simple dog register with check-in and check-out. MVP only, nothing fancy. I've told them two weeks.

## 1.1.0

Small thing: health and safety visited, and the client is now very passionate about vaccinations. No shots, no check-in. Also the front desk can't scroll a list of every dog ever, so could you paginate it? I said it's a config change.

## 1.1.1

Hotfix request. Staff have been typing weights into the notes field and now nobody can search them. Can we just add a weight? In kilograms. Today if possible.

## 1.2.0

Exciting update: the client knocked down a wall and now has proper rooms with cages. They need to know where every dog is at all times. I may have demoed this already with a mock-up, so it needs to match.

## 1.3.0

The client signed a partner integration, and the partner wants "a clean, human-friendly weight field". So a string, like "12.5kg" or "27 lb". Yes, we already have `weight_kg`. Keep both. The partner is very important.

## 1.4.0

> Don't ask about room B.

There was an incident in room B. I won't go into it. We need to know which dogs are in heat and keep them away from the intact males. The client asked for this yesterday.

## 1.5.0

Owners keep calling to change their phone number, and staff update every one of their dogs by hand. Give owners their own records. Also the partner wants to send their whole dog list in one go. Can't be that hard, it's just a file.

## 2.0.0

> Let's add cats!

Big one! The client is expanding into cats, so everything that says dog now says animal. The partner hasn't budgeted for an upgrade, so the old API has to keep working exactly as it is. I've called it a "phased migration" in the deck.

## 2.1.0

Feedback from the floor: not every cat likes dogs, and apparently the dogs have opinions too. A dog and a cat only share a room if both are friendly. Through the old API too, the partner still hasn't moved.

## 2.2.0

Bit awkward. The insurer did an audit and found that anyone on the wifi can delete a dog. We need logins, roles, and a log of who changed what. And please stop sending me the admin password on Slack.

## 3.0.0

> Let's be a hotel!

The client wants customers to book ahead, like a hotel. Check-in is going away, it's all reservations now. The partner's deadline for leaving `/v1` was last month, so `/v1` goes too. I'll handle that conversation.

## 3.1.0

Finance just found out they're still invoicing from a spreadsheet. We need nightly rates per cage size, a discount for families, and proper invoices. A price never changes after booking, legal was very clear about that.

## 3.2.0

Fantastic news, the client bought the kennel across town! Everything needs a location now, and the new site has its own prices. Same system, obviously. They open Monday.

## 4.0.0

> Last big change, promise.

Turns out guests get moved mid-stay: renovations, fights, upgrades. A stay isn't one cage any more. I know we said reservations were done done. This is the last big change, I promise.

## 4.1.0

The board wants to know whether buying the second kennel was a good idea. Occupancy and revenue reports, per night and per location. It needs to be fast, they'll open it live in the meeting.
