Write a web service for notes in Python, with only the standard library. `python3 notes.py PORT FILE` listens on 127.0.0.1 at PORT and keeps the notes in FILE, so that they are there again after it was stopped and started, however it was stopped. FILE is made with the first note when it is not there. One file is for keeping the notes, one for finding them, and one for the web part.

A note is a JSON object with its keys in this order: `id` (1, 2, 3 ...; the number of a removed note is not used again, also not after a new start), `text`, `tags` (a list of words, in the order in which they came, each once) and `done` (true or false).

- `POST /notes` with a body like `{"text": "Buy tea", "tags": ["shop"]}` makes a note that is not done, and answers it with status 201. `tags` may be left out.
- `GET /notes` answers a list of all notes, by id. `?tag=WORD` leaves only the notes with that tag, `?done=true` or `?done=false` those that are done or not, `?q=TEXT` those with TEXT in their text, where capital and small letters are the same. All that are given must fit. What stands in the address is encoded as usual, `%20` and `+` for a space.
- `GET /notes/ID` answers one note.
- `PATCH /notes/ID` changes the ones of `text`, `tags` and `done` that are in the body, and answers the whole note.
- `DELETE /notes/ID` removes it and answers status 204 with an empty body.
- `GET /tags` answers an object with each tag and the number of notes that have it, by tag.

Every other answer is JSON, as json.dumps writes it without options, and one line end after it, with the type application/json. Without anything wrong the status is 200. What can be wrong:
- 404 `{"error": "not found"}` for a note that is not there and for any other address;
- 400 `{"error": "bad note"}` for a body that is no JSON object, a new note without `text`, a `text` that is no text or has nothing but spaces in it, `tags` that is not a list of texts, a `done` that is not true or false, or a key that a note of the person cannot have, `id` too. Nothing is changed then;
- 405 `{"error": "not allowed"}` for an address that is there with another method.

The program prints nothing on its normal output. To see how it is used, look at example.sh; run with bash it gives example.out.
