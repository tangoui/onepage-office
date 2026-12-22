package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type documentProtection struct {
	open, permissions, remove       bool
	openPassword, confirm, previous *ui.Signal[string]
	doc                             *workspace.Doc
	form                            *ui.Signal[documentProtectionFormValues]
}

type documentProtectionFormValues struct {
	noPrint    bool
	noCopy     bool
	noAnnotate bool
	noEdit     bool
}

func (d *documentProtection) noPrintSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *documentProtectionFormValues) *bool { return &v.noPrint })
}

func (d *documentProtection) noCopySignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *documentProtectionFormValues) *bool { return &v.noCopy })
}

func (d *documentProtection) noAnnotateSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *documentProtectionFormValues) *bool { return &v.noAnnotate })
}

func (d *documentProtection) noEditSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *documentProtectionFormValues) *bool { return &v.noEdit })
}

type lockedOffice struct {
	open     bool
	password *ui.Signal[string]
	message  string
	paths    []string
}

func (s *Shell) queueProtectedOffice(path string) bool {
	if s.ws.FindPath(path) != nil || !supportsOfficePassword(path) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	var header [8]byte
	_, err = f.Read(header[:])
	_ = f.Close()
	if err != nil || !agile.IsEncrypted(header[:]) {
		return false
	}
	s.enqueueOfficePassword(path)
	return true
}

func (s *Shell) enqueueOfficePassword(path string) {
	for _, current := range s.lockedOffice.paths {
		if current == path {
			return
		}
	}
	s.lockedOffice.paths = append(s.lockedOffice.paths, path)
	s.lockedOffice.open = true
}

func (s *Shell) advanceOfficePassword() {
	state := &s.lockedOffice
	if len(state.paths) == 0 {
		return
	}
	path := state.paths[0]
	if task := s.legacy.tasks[path]; task != nil {
		task.cancel()
		delete(s.legacy.tasks, path)
	}
	delete(s.legacy.locked, path)
	formSignal(&state.password).Set("")
	state.message = ""
	state.paths = state.paths[1:]
	state.open = len(state.paths) > 0
}

func (s *Shell) openProtectedOffice(path, password string) error {
	ctx := context.Background()
	fileKind, _ := kind.FromPath(path)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	var attach func(*workspace.Doc)
	switch fileKind {
	case kind.DOC:
		d, err := docx.OpenWithPassword(ctx, path, password)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			v := newWordDocumentFor(d)
			v.origin, tab.Payload = info, v
		}
	case kind.PPT:
		p, err := pptx.OpenWithPassword(ctx, path, password)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			v := newPPTDocument(p)
			v.origin, tab.Payload = info, v
		}
	case kind.XLS:
		book, err := sheet.OpenWithPassword(ctx, path, password)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			v := newXLSDocument(tab, book)
			v.source.info, tab.Payload = info, v
		}
	default:
		return workspace.ErrUnsupported
	}
	tab, err := s.ws.Open(path)
	if err != nil {
		return err
	}
	attach(tab)
	s.officePasswords[tab] = password
	s.addRecent(path)
	return nil
}

func (s *Shell) drawLockedOffice(c *ui.Context) {
	state := &s.lockedOffice
	if len(state.paths) == 0 {
		return
	}
	path := state.paths[0]
	oldOpen := state.open
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("shell.protection.openEncryptedDocument"), Width: 420, Centered: true, OK: i18n.T("shell.protection.open"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(path), 13, s.palette().Ink2)
				s.protectionInput(c, i18n.T("shell.protection.passwordToOpen"), formSignal(&state.password))
				if state.message != "" {
					label(c, state.message, 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			if s.legacy.locked[path] {
				if formSignal(&state.password).Peek() != "" && s.legacy.tasks[path] == nil {
					password := formSignal(&state.password).Peek()
					formSignal(&state.password).Set("")
					state.message = ""
					s.startLegacyOpen(path, password, true)
				}
				return false
			}
			err := s.openProtectedOffice(path, formSignal(&state.password).Peek())
			if errors.Is(err, agile.ErrPassword) {
				state.message = i18n.T("shell.protection.incorrectPasswordTryAgain")
				return false
			}
			if err != nil {
				widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
			}
			return true
		},
	}, &state.open)
	if oldOpen && !state.open && len(state.paths) > 0 && state.paths[0] == path {
		s.advanceOfficePassword()
	}
}

func (s *Shell) canProtectActive() bool {
	doc := s.ws.Active()
	return s.canSaveDocument() && supportsOfficePassword(doc.Path)
}

func supportsOfficePassword(path string) bool {
	switch extension(path) {
	case "", ".pdf", ".docx", ".docm", ".pptx", ".xlsx", ".xlsm":
		return true
	}
	return false
}

func (s *Shell) openDocumentProtection(permissions bool) {
	if s.canProtectActive() {
		s.protection = documentProtection{open: true, doc: s.ws.Active(), permissions: permissions, form: ui.NewSignal(documentProtectionFormValues{noPrint: true, noCopy: true, noEdit: true})}
	}
}

func (s *Shell) protectionInput(c *ui.Context, title string, value *ui.Signal[string]) {
	ui.Row(c, func() {
		label(c, title, 13, s.palette().Ink2).Layout(layout.W(80), layout.Shrink(0))
		ui.Input(c, value).Password().A11yLabel(title).Layout(layout.H(29), layout.Grow(1), layout.MinW(0)).Changed()
	}, layout.Middle(), layout.Gap(10))
}

func (s *Shell) drawDocumentProtection(c *ui.Context) {
	state := &s.protection
	if state.remove {
		s.drawPDFRemoveProtection(c, state)
		return
	}
	title := i18n.T("shell.protection.setPasswordToOpen")
	if state.permissions {
		title = i18n.T("shell.protection.setEditingAndPrintingPermissions")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if state.permissions {
					s.protectionInput(c, i18n.T("shell.protection.permissionsPassword"), formSignal(&state.openPassword))
					label(c, i18n.T("shell.protection.withoutThePassword"), 13, s.palette().Ink2)
					ui.Checkbox(c, i18n.T("shell.protection.blockPrinting"), state.noPrintSignal()).Changed()
					ui.Checkbox(c, i18n.T("shell.protection.blockCopyingTextAndPictures"), state.noCopySignal()).Changed()
					ui.Checkbox(c, i18n.T("shell.protection.blockAddingComments"), state.noAnnotateSignal()).Changed()
					ui.Checkbox(c, i18n.T("shell.protection.blockEditingContent"), state.noEditSignal()).Changed()
				} else {
					s.protectionInput(c, i18n.T("shell.protection.passwordToOpen"), formSignal(&state.openPassword))
					s.protectionInput(c, i18n.T("shell.protection.confirmPassword"), formSignal(&state.confirm))
					ui.Paragraph(c, i18n.T("shell.protection.keepThisPasswordInASafePlaceYou")).Size(12).Color(s.palette().Ink3)
				}
				if view, ok := state.doc.Payload.(*pdfDocument); ok && view.Session.Security().Encrypted {
					s.protectionInput(c, i18n.T("shell.protection.currentPermissionsPassword"), formSignal(&state.previous))
				}
			}, layout.Pad(16), layout.Gap(9))
		},
		OnOK: func() bool {
			if formSignal(&state.openPassword).Peek() == "" {
				widget.Toast(i18n.T("shell.protection.enterAPassword"))
				return false
			}
			if !state.permissions && formSignal(&state.openPassword).Peek() != formSignal(&state.confirm).Peek() {
				widget.Toast(i18n.T("shell.protection.thePasswordsDonTMatch"))
				return false
			}
			if err := s.applyDocumentProtection(state); err != nil {
				widget.Toast(i18n.T("shell.protection.couldnTEncrypt") + err.Error())
				return false
			}
			return true
		},
	}, &state.open)
	if !state.open {
		*state = documentProtection{}
	}
}

func (s *Shell) applyDocumentProtection(state *documentProtection) error {
	doc := state.doc
	if doc != s.ws.Active() {
		return errors.New(i18n.T("shell.protection.switchToTheDocumentYouWantToEncrypt"))
	}
	if v, ok := doc.Payload.(*pdfDocument); ok {
		user, owner := formSignal(&state.openPassword).Peek(), formSignal(&state.openPassword).Peek()
		permissions := ops.UnrestrictedPDF
		if state.permissions {
			user = v.Session.Password()
			permissions = ops.PDFPermissions{Print: !state.noPrintSignal().Peek(), Copy: !state.noCopySignal().Peek(), Annotate: !state.noAnnotateSignal().Peek(), Edit: !state.noEditSignal().Peek()}
		}
		oldOwner := formSignal(&state.previous).Peek()
		if oldOwner == "" {
			oldOwner = v.ownerPassword
		}
		if oldOwner == "" {
			oldOwner = v.Session.Password()
		}
		if err := v.Session.Protect(context.Background(), oldOwner, v.Session.Password(), owner, user, permissions); err != nil {
			return err
		}
		v.ownerPassword = owner
		s.applyPDFPageOp(v, nil)
		s.pdfSaved(doc, v, doc.Path)
		widget.Toast(i18n.T("shell.protection.encrypted"))
		return nil
	}
	old := s.officePasswords[doc]
	s.officePasswords[doc] = formSignal(&state.openPassword).Peek()
	if !s.saveProtectedOffice(doc) {
		s.officePasswords[doc] = old
		return errors.New(i18n.T("shell.protection.saveTheDocumentFirst"))
	}
	widget.Toast(i18n.T("shell.protection.encryptedAPasswordIsRequiredToOpenThis"))
	return nil
}

func (s *Shell) saveProtectedOffice(doc *workspace.Doc) bool {
	switch v := doc.Payload.(type) {
	case *wordDocument:
		return s.saveWord(doc, v, false, false, false)
	case *pptDocument:
		return s.savePPT(doc, v, false, false, false)
	case *xlsDocument:
		if v.calculating {
			return false
		}
		return s.saveXLS(v, false, false)
	}
	return false
}

func (s *Shell) drawPDFRemoveProtection(c *ui.Context, state *documentProtection) {
	title := i18n.T("pdf.dropdown.removeEncryption")
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 420, Centered: true, OK: title,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.protectionInput(c, i18n.T("shell.protection.currentPermissionsPassword"), formSignal(&state.previous))
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			v, ok := state.doc.Payload.(*pdfDocument)
			if !ok || state.doc != s.ws.Active() {
				return false
			}
			owner := formSignal(&state.previous).Peek()
			if owner == "" {
				owner = v.ownerPassword
			}
			if owner == "" {
				owner = v.Session.Password()
			}
			if err := v.Session.RemoveProtection(context.Background(), owner); err != nil {
				widget.Toast(err.Error())
				return false
			}
			v.ownerPassword = ""
			s.applyPDFPageOp(v, nil)
			s.pdfSaved(state.doc, v, state.doc.Path)
			widget.Toast(i18n.T("pdf.dropdown.encryptionRemoved"))
			return true
		},
	}, &state.open)
	if !state.open {
		*state = documentProtection{}
	}
}

func (s *Shell) pdfProtectionMenu() []widget.MenuItem {
	v := s.activePDF()
	enabled := s.canProtectActive() && v != nil && v.Session != nil && v.Session.Security().Encrypted
	return []widget.MenuItem{
		{Label: i18n.T("shell.protection.setPasswordToOpen2"), Icon: "lock", Run: func() { s.openDocumentProtection(false) }},
		{Separator: true},
		{Label: i18n.T("pdf.dropdown.removeEncryption"), Icon: "lock", Disabled: !enabled, Run: func() {
			s.protection = documentProtection{open: true, remove: true, doc: s.ws.Active()}
		}},
		{Separator: true},
		{Label: i18n.T("shell.protection.setEditingAndPrintingPermissions2"), Icon: "valid", Run: func() { s.openDocumentProtection(true) }},
	}
}
