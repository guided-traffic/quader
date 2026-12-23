import { Avatar } from '../../api/identity-api';
import { Versioned } from '../../api/repositories-api';
import { Cut } from './crop';

/** Whose picture the card and the dialog are about (R-UI-051): a user's avatar, or the icon of a project or a repository. */
export type PictureSubject =
  | { readonly kind: 'user' }
  | { readonly kind: 'project'; readonly name: string }
  /** `name` is `<project>/<repository>`, `format` the key of its format, whose icon stands on the picture in lists. */
  | { readonly kind: 'repository'; readonly name: string; readonly format: string };

/** The calls of one subject's picture (R-API-055). */
export interface PictureAccess {
  read(): Promise<Versioned<Avatar>>;
  /** The whole picture, as it was sent. */
  source(): Promise<Blob>;
  set(image: Blob, cut: Cut): Promise<Avatar>;
  recut(cut: Cut, etag: string): Promise<Avatar>;
  remove(): Promise<void>;
}

/** A place a picture appears in: its name and its side there in pixels, as the dialog previews it. */
export interface PicturePlace {
  readonly name: string;
  readonly side: number;
  /** The format's icon stands on the picture's corner. */
  readonly badge?: boolean;
}

export function dialogTitle(subject: PictureSubject): string {
  return subject.kind === 'user'
    ? $localize`:@@picture.title.avatar:Your avatar`
    : $localize`:@@picture.title.icon:Icon of ${subject.name}:name:`;
}

export function placesOf(subject: PictureSubject): readonly PicturePlace[] {
  const lists = $localize`:@@picture.place.lists:Lists`;
  if (subject.kind === 'user') {
    return [
      { name: $localize`:@@picture.place.profile:Profile`, side: 96 },
      { name: $localize`:@@picture.place.top-bar:Top bar`, side: 32 },
    ];
  }
  if (subject.kind === 'project') {
    return [
      { name: lists, side: 32 },
      { name: $localize`:@@picture.place.side-bar:Side bar`, side: 20 },
    ];
  }
  return [
    { name: $localize`:@@picture.place.repository:Repository page`, side: 40 },
    { name: lists, side: 32, badge: true },
  ];
}

/** The card's words: what the picture is for, and who can open the whole of it. */
export interface CardTexts {
  readonly purpose: string;
  readonly kept: string;
  readonly remove: string;
  readonly saved: string;
  readonly removed: string;
  readonly removeTitle: string;
  readonly removeText: string;
}

export function cardTexts(kind: PictureSubject['kind']): CardTexts {
  if (kind === 'user') {
    return {
      purpose: $localize`:@@avatar.intro:Other users see this image next to your name. Without one, Quader shows a generated robot that is yours alone.`,
      kept: $localize`:@@picture.kept.avatar:Quader keeps the whole picture so that you can change the section later; only you can open it.`,
      remove: $localize`:@@avatar.remove:Remove avatar`,
      saved: $localize`:@@avatar.saved:Avatar saved.`,
      removed: $localize`:@@avatar.removed:Avatar removed.`,
      removeTitle: $localize`:@@avatar.remove-title:Remove your avatar?`,
      removeText: $localize`:@@avatar.remove-text:Your avatar is replaced by the generated one.`,
    };
  }
  const project = kind === 'project';
  return {
    purpose: project
      ? $localize`:@@picture.purpose.project:Shown next to the project's name. Without one, Quader shows its first letter.`
      : $localize`:@@picture.purpose.repository:Shown next to the repository's key. Without one, Quader shows the icon of its format.`,
    kept: $localize`:@@picture.kept.icon:Quader keeps the whole picture so that the section can be changed later; only those who may change the icon can open it.`,
    remove: $localize`:@@picture.remove:Remove icon`,
    saved: $localize`:@@picture.saved:Icon saved.`,
    removed: $localize`:@@picture.removed:Icon removed.`,
    removeTitle: $localize`:@@picture.remove-title:Remove the icon?`,
    removeText: project
      ? $localize`:@@picture.remove-text.project:The project is shown with its first letter again.`
      : $localize`:@@picture.remove-text.repository:The repository is shown with the icon of its format again.`,
  };
}
