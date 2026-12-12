import { Pipe, type PipeTransform } from '@angular/core';
import { type Params, type Translation, translator } from './i18n';

/**
 * The kit's own words (top bar, menus, pager, footer, the API's errors), English the source. German
 * says Sie and uses the sign-in pages' terms (backend/internal/i18n/catalogs/de.json).
 */
const en = {
  'lang.label': 'Language',
  'lang.menu': 'Language: {name}',
  'menu.account': '{name}, account menu',
  'menu.admin': 'Administration',
  'menu.profile': 'My profile',
  'menu.light': 'Light mode',
  'menu.dark': 'Dark mode',
  'menu.sign_out': 'Sign out',
  'footer.docs': 'Documentation',
  'footer.attributions': 'Attributions',
  'pager.label': 'Pages',
  'pager.size': 'Page size',
  'pager.prev': 'Previous page',
  'pager.next': 'Next page',
  'pager.page': 'Page {n}',
  'apps.filter': 'Filter applications',
  'apps.none_match': 'No applications match',
  'apps.empty': 'No applications available.',
  'digits.label': 'Code',
  'digits.digit': 'Digit {i} of {total}',
  // The API's errors, by code (api.<code>) or, where a code has several messages, by message (API_MESSAGES).
  'api.error': 'Something went wrong. Please try again.',
  'api.internal': 'Something went wrong. Please try again.',
  'api.unauthenticated': 'Sign in again.',
  'api.forbidden': 'You may not do this.',
  'api.not_found': 'This no longer exists.',
  'api.throttled': 'Too many attempts. Try again later.',
  'api.proof_required': "Confirm it's you first: your passkey or authenticator code.",
  'api.wrong_code': 'That code or passkey was not accepted.',
  'api.passkey_failed': 'The passkey could not be registered.',
  'api.expired': 'The set-up has expired. Start again.',
  'api.too_many_passkeys': 'You already have the most passkeys allowed. Remove one first.',
  'api.totp_exists': 'An authenticator app is already set up. Remove it first.',
  'api.method_off': 'This kind of second factor is not offered.',
  'api.has_second_factor': 'Confirm it with your authenticator app or passkey.',
  'api.no_second_factor': 'Set up a second factor first.',
  'api.requested': 'A request for this group is already open.',
  'api.member': 'Already a member of the group.',
  'api.not_member': 'Not a member of the group.',
  'api.no_expiry': 'The membership has no expiry.',
  'api.conflict': 'This already exists.',
  'api.too_large': 'The file is too large.',
  'api.bad_request': 'The request was not understood.',
  'api.configured': 'Set by configuration.',
  'api.locked': 'Locked by the default.',
  'api.not_empty': 'The folder is not empty.',
  'api.root': 'The root folder cannot be renamed, moved or deleted.',
  'api.cycle': 'A folder cannot be moved below itself.',
  'api.not_awaiting': 'The user is not awaiting approval.',
  'api.too_deep': 'The folders are nested too deep.',
  'api.own_password': 'You cannot delete your own password.',
  'api.no_password': 'The user has no password.',
  'api.public_client': 'A public client has no secret.',
  'api.inactive': 'The user is disabled.',
  'api.username_taken': 'This username is taken.',
  'api.email_taken': 'This email belongs to another account.',
  'api.name_taken': 'This name is taken.',
  'api.cross_origin': 'Request refused: it came from another site.',
  'api.email_admin_only': 'Only an administrator can change your email.',
  'api.names_only': 'You may change only your names.',
  'api.image_256k': 'The image must be at most 256 KiB.',
  'api.image_2m': 'The image must be at most 2 MiB.',
  'api.not_an_image': 'This file is not an image.',
  'api.request_decided': 'This request was decided meanwhile.',
  'api.not_offered_language': 'This language is not offered.',
  'field.required': 'Required.',
  'field.too_short': 'Too short.',
  'field.too_long': 'Too long.',
  'field.control': 'Contains invisible characters.',
  'field.compat': 'Contains compatibility characters, such as fullwidth letters.',
  'field.white_space': 'Must not contain spaces.',
  'field.trim': 'Must not begin or end with a space.',
  'field.at': 'Must not contain "@".',
  'field.email_bare': 'Enter the address alone, such as alice@example.org.',
  'field.name': 'Must be 1 to 64 characters, without control characters.',
};

const de: Translation<typeof en> = {
  'lang.label': 'Sprache',
  'lang.menu': 'Sprache: {name}',
  'menu.account': '{name}, Kontomenü',
  'menu.admin': 'Administration',
  'menu.profile': 'Mein Profil',
  'menu.light': 'Helles Design',
  'menu.dark': 'Dunkles Design',
  'menu.sign_out': 'Abmelden',
  'footer.docs': 'Dokumentation',
  'footer.attributions': 'Lizenzhinweise',
  'pager.label': 'Seiten',
  'pager.size': 'Einträge pro Seite',
  'pager.prev': 'Vorherige Seite',
  'pager.next': 'Nächste Seite',
  'pager.page': 'Seite {n}',
  'apps.filter': 'Anwendungen filtern',
  'apps.none_match': 'Keine Anwendung passt',
  'apps.empty': 'Keine Anwendungen verfügbar.',
  'digits.label': 'Code',
  'digits.digit': 'Ziffer {i} von {total}',
  'api.error': 'Etwas ist schiefgelaufen. Bitte versuchen Sie es erneut.',
  'api.internal': 'Etwas ist schiefgelaufen. Bitte versuchen Sie es erneut.',
  'api.unauthenticated': 'Melden Sie sich erneut an.',
  'api.forbidden': 'Das dürfen Sie nicht.',
  'api.not_found': 'Das gibt es nicht mehr.',
  'api.throttled': 'Zu viele Versuche. Versuchen Sie es später erneut.',
  'api.proof_required': 'Bestätigen Sie zuerst, dass Sie es sind: mit Ihrem Passkey oder dem Code Ihrer Authenticator-App.',
  'api.wrong_code': 'Dieser Code oder Passkey wurde nicht akzeptiert.',
  'api.passkey_failed': 'Der Passkey konnte nicht registriert werden.',
  'api.expired': 'Die Einrichtung ist abgelaufen. Beginnen Sie erneut.',
  'api.too_many_passkeys': 'Sie haben bereits die höchstens erlaubte Zahl an Passkeys. Entfernen Sie zuerst einen.',
  'api.totp_exists': 'Eine Authenticator-App ist bereits eingerichtet. Entfernen Sie sie zuerst.',
  'api.method_off': 'Diese Art von zweitem Faktor wird nicht angeboten.',
  'api.has_second_factor': 'Bestätigen Sie es mit Ihrer Authenticator-App oder Ihrem Passkey.',
  'api.no_second_factor': 'Richten Sie zuerst einen zweiten Faktor ein.',
  'api.requested': 'Für diese Gruppe ist bereits eine Anfrage offen.',
  'api.member': 'Bereits Mitglied der Gruppe.',
  'api.not_member': 'Kein Mitglied der Gruppe.',
  'api.no_expiry': 'Die Mitgliedschaft läuft nicht ab.',
  'api.conflict': 'Das gibt es bereits.',
  'api.too_large': 'Die Datei ist zu groß.',
  'api.bad_request': 'Die Anfrage wurde nicht verstanden.',
  'api.configured': 'Durch die Konfiguration festgelegt.',
  'api.locked': 'Durch die Vorgabe gesperrt.',
  'api.not_empty': 'Der Ordner ist nicht leer.',
  'api.root': 'Der oberste Ordner kann nicht umbenannt, verschoben oder gelöscht werden.',
  'api.cycle': 'Ein Ordner kann nicht unter sich selbst verschoben werden.',
  'api.not_awaiting': 'Der Benutzer wartet nicht auf Freigabe.',
  'api.too_deep': 'Die Ordner sind zu tief verschachtelt.',
  'api.own_password': 'Sie können Ihr eigenes Passwort nicht löschen.',
  'api.no_password': 'Der Benutzer hat kein Passwort.',
  'api.public_client': 'Ein öffentlicher Client hat kein Secret.',
  'api.inactive': 'Der Benutzer ist deaktiviert.',
  'api.username_taken': 'Dieser Benutzername ist vergeben.',
  'api.email_taken': 'Diese E-Mail-Adresse gehört zu einem anderen Konto.',
  'api.name_taken': 'Dieser Name ist vergeben.',
  'api.cross_origin': 'Anfrage abgelehnt: Sie kam von einer anderen Website.',
  'api.email_admin_only': 'Nur die Administration kann Ihre E-Mail-Adresse ändern.',
  'api.names_only': 'Sie dürfen nur Ihre Namen ändern.',
  'api.image_256k': 'Das Bild darf höchstens 256 KiB groß sein.',
  'api.image_2m': 'Das Bild darf höchstens 2 MiB groß sein.',
  'api.not_an_image': 'Diese Datei ist kein Bild.',
  'api.request_decided': 'Über diese Anfrage wurde inzwischen entschieden.',
  'api.not_offered_language': 'Diese Sprache wird nicht angeboten.',
  'field.required': 'Pflichtfeld.',
  'field.too_short': 'Zu kurz.',
  'field.too_long': 'Zu lang.',
  'field.control': 'Enthält unsichtbare Zeichen.',
  'field.compat': 'Enthält Kompatibilitätszeichen, etwa Buchstaben voller Breite.',
  'field.white_space': 'Darf keine Leerzeichen enthalten.',
  'field.trim': 'Darf nicht mit einem Leerzeichen beginnen oder enden.',
  'field.at': 'Darf kein „@“ enthalten.',
  'field.email_bare': 'Geben Sie nur die Adresse ein, etwa alice@example.org.',
  'field.name': 'Muss 1 bis 64 Zeichen lang sein, ohne Steuerzeichen.',
};

export type KitKey = keyof typeof en;

/** The kit's t. */
export const kt = translator({ en, de });

/** The kit's own `t` pipe, for the kit's templates. */
@Pipe({ name: 't', pure: false })
export class KitT implements PipeTransform {
  transform(key: KitKey, params?: Params): string {
    return kt(key, params);
  }
}

/** Server messages whose code has several (validation reasons, conflicts, refusals), by the entry that says them. */
const API_MESSAGES: Readonly<Record<string, KitKey>> = {
  'you may not do this': 'api.forbidden',
  'no such object': 'api.not_found',
  'no such group': 'api.not_found',
  'no such passkey': 'api.not_found',
  'no such request': 'api.not_found',
  'no such allowed app': 'api.not_found',
  'malformed or out of range': 'api.bad_request',
  'malformed JSON body': 'api.bad_request',
  'already exists': 'api.conflict',
  'cross-origin request refused': 'api.cross_origin',
  'only an administrator can change your email': 'api.email_admin_only',
  'you may change only your names': 'api.names_only',
  'the image must be at most 256 KiB': 'api.image_256k',
  'the image must be at most 2 MiB': 'api.image_2m',
  'no such request: decided meanwhile': 'api.request_decided',
  'not an offered language': 'api.not_offered_language',
  'username already exists': 'api.username_taken',
  'email already exists': 'api.email_taken',
  'name already exists': 'api.name_taken',
  required: 'field.required',
  'too short': 'field.too_short',
  'too long': 'field.too_long',
  'contains control or invisible characters': 'field.control',
  'contains compatibility characters (e.g. fullwidth letters)': 'field.compat',
  'contains white space': 'field.white_space',
  'has leading or trailing white space': 'field.trim',
  'contains "@"': 'field.at',
  'must be a bare address such as alice@example.org': 'field.email_bare',
  'must be 1 to 64 characters without control characters': 'field.name',
};

/** Codes whose message varies: translated by message only, else shown as sent. */
const BY_MESSAGE = new Set(['invalid', 'conflict', 'forbidden', 'not_found', 'too_large', 'bad_request']);

/**
 * An API error's words in the current language: by its message where the code has several, else by
 * its code; a message without an entry is shown as the server sent it (English).
 */
export function apiText(code: string, message: string | undefined): string {
  const byMessage = message !== undefined ? API_MESSAGES[message] : undefined;
  if (byMessage) return kt(byMessage);
  if (message !== undefined && BY_MESSAGE.has(code)) return message;
  const key = `api.${code}` as KitKey;
  return key in en ? kt(key) : (message ?? kt('api.error'));
}
