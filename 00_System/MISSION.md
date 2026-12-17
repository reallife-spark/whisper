# Mission

Give this machine a reliable, local-first voice turn for OpenCode: press a key, speak a prompt, have it transcribed and normalized, and hear the response without sending audio to a new cloud service.

Done looks like:

- a verified map of where OpenCode reads global and project configuration;
- the voice plugin loaded from the active global config, with a backup and rollback path;
- a tested bridge that submits prompts and speaks only sanitized idle responses;
- audio dependencies and models recorded, with hardware gaps reported honestly;
- hands-free triggers behind flags, with spoken approval never treated as implicit approval.
