# Final fix

## Commit

Fix record reading drift in ADR paths and headings

The final gate found that the record reader and the summary writer could drift on
headings, that Windows ADR paths kept backslashes, and that `RenderPRBody`
advertised an error it could never return. The fixes give each heading and path
one source, cover `DirSource` read failures, and remove the dead error path so
callers cannot forget to check a result that always succeeds.
