import type { Feed, Folder } from '../api';
import type { LibraryScope } from '../state';

export interface SidebarProps {
  scope: LibraryScope;
  unreadOnly: boolean;
  onNavigate: (url: string) => void;
  onRequestAddFeed: () => void;
  onRequestNewFolder: (feed: Feed, opener?: HTMLElement) => void;
  onRequestRenameFeed: (feed: Feed, opener?: HTMLElement) => void;
  onRequestRenameFolder: (folder: Folder, opener?: HTMLElement) => void;
  onMoveFeed: (feed: Feed, folderId: string | null) => Promise<void>;
  onRequestImportOpml: () => void;
  onRequestImportBookmarks: () => void;
  /** `SP-ADD-1`: opens the add-link dialog from the read-later row menu. */
  onRequestAddLink: (opener?: HTMLButtonElement | MouseEvent) => void;
}
