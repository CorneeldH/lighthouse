---
type: added
---
The `demo-video` pack can now choose a voice by name or ID: the new `voices` command lists the voices of the account, and `demo_video.voice` in `lighthouse.toml` sets one by name or ID. Bart stays the default, and looking up a name needs an ElevenLabs key with the `voices_read` permission; an ID does not.
