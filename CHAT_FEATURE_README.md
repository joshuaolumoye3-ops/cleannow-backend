# Chat Feature — Full Integration Guide

## What changed / what's new

### Backend (Go)
| File | Status | Purpose |
|---|---|---|
| `models/chat_message.go` | **replaced** | Adds attachment fields (`file_url`, `file_name`, `file_size`, `file_mime_type`, `file_public_id`) and booking-tag snapshot fields (`has_booking_tag`, `tag_service_name`, `tag_scheduled_date`, `tag_scheduled_time`, `tag_status`). `content` is now nullable/optional since image/file messages may have empty text. |
| `migrations/add_chat_attachments_and_tags.sql` | **new** | Run against your DB (or let GORM AutoMigrate handle it if you use `db.AutoMigrate(&models.ChatMessage{})` on boot). |
| `services/chat_service.go` | **replaced** | Cursor pagination default is now **20** (was 50). Adds `SaveMessageParams` (supports tag + attachment), `BuildBookingTagSnapshot`, `GetConversations` (paginated chat list), `GetTotalUnreadCount`. Message-type now allows `text \| image \| file`. `IsChatStatusAllowed` extended to include `DISPUTED`, `REVIEWING`, `REVIEWED` so chat stays open through those booking states. |
| `services/platform_settings_helper.go` | **new** | Thin named wrapper (`FetchOrCreatePlatformSettingsModel`) so the chat upload path has an explicit way to fetch Cloudinary credentials from `PlatformSettings`. |
| `utils/chat_upload.go` | **new** | `UploadChatAttachment` — streams directly to Cloudinary (image or raw/file resource type), **never writes to local disk**. Validates MIME type + 15MB size cap. `DeleteChatAttachment` for cleanup if you later add message deletion. |
| `controllers/chat_controller.go` | **replaced** | Adds `UploadChatFile` (multipart upload endpoint) and `GetChatConversations` (chat list). `SendChatMessage` now accepts `tagged_booking_id`, `file_url`, `file_name`, `file_size`, `file_mime_type`. Read receipts only auto-mark on the *first* page load (no `before` cursor), not on backward pagination. |
| `websocket/client.go` | **replaced** | Read pump now accepts the same tag/attachment fields over the live socket, plus `client_temp_id` so the sending device can reconcile its own optimistic bubble with the server-confirmed copy without a duplicate appearing. |
| `websocket/hub.go` | **unchanged** | No changes needed — broadcast-by-room logic already fits. |
| `routes/chat_routes.go` | **replaced** | Adds `GET /chat/conversations` and `POST /chat/:booking_id/upload`. |
| `models/notification_events.go` | **new (conditional)** | Only add if `EventNewChatMessage` isn't already defined elsewhere in your `models` package. |

### Frontend (Expo / React Native)
| File | Status | Purpose |
|---|---|---|
| `api/client.ts` | **replaced** | Exports `API_BASE_URL` and new `getWebSocketOrigin()` helper so REST and WS share one source of truth for host/port. |
| `api/chat.ts` | **new** | Typed REST client: `getMessages`, `sendMessage`, `uploadFile` (multipart), `getConversations`. |
| `hooks/useChatSocket.ts` | **new** | Low-level WebSocket connection manager: auto-reconnect with exponential backoff, exposes `status` and `sendViaSocket`. |
| `hooks/useChat.ts` | **new** | Thread-level state: initial 20-message load, `loadMore()` for infinite scroll-up pagination, optimistic send (tries socket first, falls back to REST), failed-message retry, dedupes socket echoes of your own sends via `client_temp_id`. |
| `hooks/useChatUpload.ts` | **new** | Wraps `expo-image-picker` / `expo-document-picker` + upload-to-backend. |
| `hooks/useConversations.ts` | **new** | Paginated (20/page) chat list state with pull-to-refresh. |
| `components/chat/BookingTagChip.tsx` | **new** | Renders the booking tag — dismissible (`onCancel`) in the composer, static inside sent bubbles. |
| `components/chat/ChatBubble.tsx` | **new** | Renders text / image / file / tag, read receipts, "Sending…" and "Failed — tap to retry" states. |
| `components/chat/ChatComposer.tsx` | **new** | Text input + attach menu (camera / library / document) + tag preview row above the input, with a cancel (×) button. |
| `components/chat/ConversationListItem.tsx` | **new** | Shared chat-list row (avatar, name, last message preview, relative time, unread badge). |
| `app/(client)/chat/index.tsx` | **new** | Client chat list screen. |
| `app/(client)/chat/[bookingId].tsx` | **new** | Client chat thread screen — replaces the old mock `ChatThread`. |
| `app/(cleaner)/chat/index.tsx` | **replaces the mock `CleanerChat`** | Cleaner chat list screen. |
| `app/(cleaner)/chat/[bookingId].tsx` | **new** | Cleaner chat thread screen — replaces `app/(cleaner)/jobs/[id]/chat.tsx`. |
| `app/(client)/bookings/[id].tsx` | **replaced** | Adds a "Chat with {cleaner}" button that navigates to the thread **with the booking tag pre-attached** via route params. |
| `app/(cleaner)/jobs/active-chat-button-patch.md` | **new (instructions, not code)** | Exact snippet to update the existing "Message Customer" button in `app/(cleaner)/jobs/[id]/active.tsx` to pass the tag too. Delete the old mock `chat.tsx` under that folder once applied. |

## Required model field (please confirm)

`services/chat_service.go` (`buildConversationSummary`) reads `otherUser.ProfilePhotoURL`
and `models/chat_message.go`/booking-detail screens already reference
`profile_photo_url` in JSON. If your `models.User` struct doesn't yet have this field,
add:

```go
ProfilePhotoURL string `gorm:"type:varchar(1000)" json:"profile_photo_url"`
```

## Environment / setup checklist

1. **Run the migration** (`migrations/add_chat_attachments_and_tags.sql`) or ensure
   `AutoMigrate(&models.ChatMessage{})` runs on boot.
2. **Cloudinary credentials** must be set — either in `platform_settings` (DB row, via
   your admin settings screen) or as env vars `CLOUDINARY_CLOUD_NAME`,
   `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET`. Chat file/image uploads will return a
   clear 400 error if neither is configured — **files are never saved to local disk as a
   fallback**, by design, since you asked for Cloudinary-only storage for chat.
3. **Frontend packages needed** (add if not already present):
   ```
   npx expo install expo-document-picker
   ```
   (`expo-image-picker` is already used elsewhere in your app.)
4. **`EXPO_PUBLIC_API_URL`** should point at your API root including `/api/v1` — the
   same variable already used by `api/client.ts`; the WebSocket origin is derived from
   it automatically.
5. Delete the two now-obsolete mock files once you've verified the new screens work:
   - `app/(cleaner)/jobs/[id]/chat.tsx` (mock `ChatThread`)
   - The old placeholder `app/(cleaner)/chat.tsx` (mock `CleanerChat`) — replaced by
     `app/(cleaner)/chat/index.tsx`.

## How the pieces fit together

- **Chat list** (`/chat/conversations`): one row per booking with ≥1 chat message,
  ordered by most recent activity, 20 per page, with per-thread and total unread counts.
- **Thread** (`/chat/:booking_id/messages`): loads latest 20 oldest-first; scrolling to
  the top of the loaded list triggers `loadMore()`, which calls the same endpoint with
  `?before=<oldest_message_id>` to fetch the next older page. Read receipts are marked
  only on the initial (non-paginated) load.
- **Real-time**: `POST /chat/:booking_id/messages` (or the WebSocket send) broadcasts to
  every connected client in that booking's room via the existing `Hub`. The sending
  device's own optimistic bubble is reconciled (not duplicated) using `client_temp_id`.
- **Booking tag**: attached client-side by navigating to the thread with `tagBookingId`
  + snapshot fields as route params (see the "Chat with {cleaner}" button and the patch
  note for "Message Customer"). It shows as a dismissible chip above the composer; on
  send, the backend snapshots the booking's service/date/time/status onto that one
  message permanently (`has_booking_tag` + `tag_*` columns) so it never changes even if
  the booking is later modified.
- **Attachments**: picked client-side → `POST /chat/:booking_id/upload` (multipart) →
  backend streams straight to Cloudinary (`resource_type` = `image` or `raw`) → returns
  `file_url` + metadata → client calls `sendMessage` referencing that URL. The file
  bytes never touch our own server disk or database — only the Cloudinary secure URL and
  small metadata fields are persisted.
