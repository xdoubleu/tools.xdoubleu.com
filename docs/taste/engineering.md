# Taste: engineering

How Taste is built, and the technical decisions behind it.

## Tried and rejected

So nothing here is tried again without a new reason.

**LLM**

- A separate judge model: a second call and failure path for one user.
- A token budget in the app: more code than the key's limit for the same protection.
