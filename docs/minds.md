# Minds & Personalities

## Choose a model

Open **Inference settings** in the dashboard. Pick an engine, enter its base URL, save, and select **List models**. Enter a model displayed by your service, save again, and select **Test connection**. The test uses a synthetic greeting and reports the measured generation rate when the backend supplies enough information. A model must already be installed through the inference engine.

| Engine | Typical loopback URL | API |
| --- | --- | --- |
| Ollama | http://127.0.0.1:11434 | Native model and generation routes |
| llama.cpp | http://127.0.0.1:8080 | Chat Completions with a selected model, completion route with the loaded default |
| LM Studio | http://127.0.0.1:1234/v1 | OpenAI-compatible Chat Completions |
| OpenAI-compatible server | Server's HTTPS base URL | Chat Completions and model listing |

Authentication for compatible endpoints reads the runtime environment variable `FAMILIAR_INFERENCE_API_KEY`. Set `FAMILIAR_INFERENCE_API_ORIGIN` to the exact scheme, host and port that may receive the key. Keep those values in private service configuration. They are absent from resident data and migration snapshots. The local HTTP option is limited to loopback. Redirects are rejected.

To use inference on another machine, pair it, configure its model, and enable **Allow trusted hosts to use this provider**. Select that host in the familiar's privacy settings. In **Mind and personality**, the familiar can use the host default, its local provider, a selected trusted peer, or offline dialogue. Each familiar may specify a model override for its local provider. A household member's IP or UUID does not change its residence.

Private memories and conversation history are sent to loopback inference by default. HTTPS services receive limited state and the owner's current message unless the owner enables **Allow private context at this endpoint**. Trusted-peer requests omit private memories and conversation history. Conversation history is optional and capped at 16 lines per familiar. Model output supplies dialogue only. The existing behaviour engine controls objects, activities and ownership. Battery Saver and resource pressure can keep generation offline. Timeout, cancellation, migration and unavailable backends leave local dialogue available.

## Food, fetch and digging

Create food from **Virtual workspace → Habitat** or offer it directly. A familiar approaches a real food object before consuming it. Feeding is optional, and appetite carries no starvation or health penalties.

Place a ball, select it in the workspace, choose one to three other local players, choose **Fetch**, and select **Start game**. The residents take turns retrieving a single reserved ball and returning it to a companion. Available awake residents join if they have sufficient energy. Moving the ball during its approach updates the target. The game ends after two turns per player or a timeout. The same object panel supports passing a toy, investigating an object, and taking turns with a puzzle. **Interact** offers chase, tag and joint exploration.

Use **Dig here** with the workspace coordinates. An exploring familiar can also choose an eligible location autonomously. **Habitat settings** controls the cooldown, stash limit, food discoveries, dirt particles, and a weighted JSON table. Use keys such as `cookie`, `ball`, `component`, `wood`, `crystal`, `rare collectible`, `empty`, and `stash`. A blank table uses the defaults. The shared stash checkbox permits other residents to discover and recover an object. Buried items remain in the host world, and retrieval reuses the same object ID. A second local resident can join an active dig through **Invite helper to dig**.

## Resting and image fragments

Place materials and request pillows, cushions, nests, blankets, beds or a sleeping corner from the blueprint list. Select the finished piece and use the resting action to make it a preferred spot. The owner can allow another resident to share it. Moving or removing a resting place updates the familiar's activity. Workspace ownership labels derive from current resident names.

Generate a texture or explicitly import a 4, 8, 16 or 32-pixel-square fragment from an image file. For wallpaper colours you may select the wallpaper image by hand. The dashboard crops a small centre fragment locally before saving RGB data. Capturing live screen contents is unavailable. A fragment can be moved, hidden or removed, or used in a pixel mosaic blueprint. Private fragment pixels remain on the originating host unless the owner explicitly permits portable inventory and places the fragment into that inventory. Live-screen permissions and private application content are never consulted. Model context receives object names only.

## Language, species and speech

Interface language is stored on the host. A familiar's English or German speech setting travels with it. Create a wolf, cat, fox or small dragon, or change species in **Mind and personality**. Existing colours remain editable. Windows speech bubbles wrap, follow the familiar, and use reading time based on message length. **Speech bubbles** controls when the familiar speaks. Long owner conversations can be read in the individual dashboard. Original names and remembered text retain their Unicode characters and language.
