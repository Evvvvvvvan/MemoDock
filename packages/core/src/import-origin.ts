// Only in-process parsers can mark an import. Neither JSON nor a public upsert's
// string-valued importOrigin field can supply this key.
export const trustedImportOrigin = Symbol('importOrigin');
