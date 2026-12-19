# LLM

How taste's model calls run.

## Intent

- One provider, OpenRouter, through a minimal client asking for strict JSON, with usage and cost logged per call. One model writes the profile, proposes and scores picks; catalogue verification is the check.
- Generation runs only in jobs: it takes longer than a request may.
- The hard cost ceiling is the credit limit on a dedicated key. Without a key, the feature is off and says so.

## Not

- A separate judge model: a second call and failure path for one user.
- A token budget in the app: more code than the key's limit for the same protection.
