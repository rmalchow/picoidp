## ADDED Requirements

### Requirement: Avatar
A user SHALL have at most one avatar: a PNG, JPEG or WebP image of at most 256 KiB and at most 512 pixels
in width and height, recognised by decoding the image, not by a declared content type. The image
dimensions SHALL be checked before the image is decoded in full. The stored image SHALL be produced by the
idp's own encoder from the decoded pixels, as JPEG for a JPEG and as PNG otherwise, so that no metadata or
other bytes of the upload are kept. Setting an avatar SHALL replace the previous one; concurrent settings for one user SHALL each succeed,
the last one winning. Setting or removing an avatar SHALL advance the user's last-update time. Setting and removing
an avatar SHALL be directory writes, audited without the image data. Deleting a user SHALL delete the
avatar.

#### Scenario: Format from the pixels
- **WHEN** a JPEG and, for another user, a WebP image are set as avatars
- **THEN** the first is stored as a JPEG and the second as a PNG

#### Scenario: Too large in pixels
- **WHEN** a PNG of 4000×3000 pixels and 200 KiB is set as an avatar
- **THEN** it is refused naming the avatar, and the previous avatar remains

#### Scenario: Metadata dropped
- **WHEN** a JPEG carrying EXIF location data is set as an avatar
- **THEN** the stored image carries no EXIF data

#### Scenario: Set recorded
- **WHEN** alice sets her avatar
- **THEN** a `user.avatar.set` event targets alice and its detail holds the format and size but no image data
