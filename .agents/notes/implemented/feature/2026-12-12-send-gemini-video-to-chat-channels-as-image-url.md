# Agent Note: Send a Gemini request's video to chosen Chat channels as image_url

Status: implemented

## Problem

「Gemini-Ultra」 is served by channel #21. It is an OpenAI-type channel pointing at 吱吱鼠
(`usdj.zzshu.cc`). On 2026-12-12 a six-second test clip went to `gemini-4-neon` in several
shapes. Sent straight to 吱吱鼠, Chat `image_url` or `file` with a `data:video/mp4` URL was
answered correctly, and so was `image_url` with an mp4 link. Gemini-native `inline_data` was
answered too. Chat `video_url` was dropped without an error. Through CoreCode, every Chat shape
behaved the same as direct, but a Gemini-native request (`/v1beta/models/...:generateContent`)
got "NO VIDEO" back. `geminiMediaToChatContent` converts that request to Chat for an OpenAI
channel, and it has no Chat part for `video/*`, so it omitted the part with an
`unsupported_media_type` diagnostic.

## Decision

- **A per-channel option.** `global.chat_video_as_image_url_channel_ids` (empty by default)
  lists the Chat channels that read a video from `image_url`. `RelayInfo.ConvOptions` sets
  `convmeta.Options.ChatVideoAsImageURL` when the attempt's channel is listed. The flag is
  rebuilt when a retry moves to another channel.
- **For those channels,** a `video/*` `inlineData` becomes `image_url` with a
  `data:<mime>;base64,` URL, and a `video/*` `fileData` becomes `image_url` with its URI. These
  are the shapes 吱吱鼠 was shown to read.
- **Every other channel is unchanged.** The part is still omitted with the diagnostic, because
  a standard Chat upstream rejects a video in `image_url`.

## Alternatives considered

- **Always send video as image_url.** OpenAI and most compatible upstreams answer 400 for a
  non-image URL. That would turn a silently dropped part into a failed request on every other
  channel.
- **A Gemini-type channel beside #21.** 吱吱鼠 answers the native endpoint, but a second channel
  splits the group's routing and its pricing sync (`upstream-prices.py` maps channels one by
  one). It would also leave Chat-side clients unaffected anyway.
- **Use `video_url`.** 吱吱鼠 drops it silently, both directly and through CoreCode.

## Testing

- `TestGeminiToOpenAIChatSendsVideoAsImageURLOnlyWhenEnabled` checks the wire body. With the
  flag off, there is no `video/mp4` in it and a diagnostic is recorded. With the flag on, there
  are two `image_url` parts, the data URL and the link. Disabling either new branch fails it.
- `TestRelayInfoConvOptionsChatVideoAsImageURL` checks the flag: it is on for a listed channel,
  off for an unlisted one, and off without channel meta.
- To roll out, set the option to `[21]` after the release. Then send the same clip through
  `/v1beta` and expect the three colours back.
