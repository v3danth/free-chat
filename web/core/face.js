// Drift: the masked face everyone has, drawn by the server from a name.
// The app and the face page (/faces) both show faces, so they build the
// address the same way.

// faceKey is a name as the face route reads it. The server folds the name
// too; folding it here as well keeps one browser cache entry per face.
export const faceKey = (name) => (name || '').normalize('NFKC').trim().replace(/\s+/g, ' ').toLowerCase() || 'stranger';

// faceURL is the face drawn for name in gender's colours, or wearing a
// pride flag (internal/avatar/flag.go).
export const faceURL = (name, gender, flag) => `/avatar/v3/${flag ? `flag-${flag}` : gender}/${encodeURIComponent(faceKey(name))}`;
