# Formal copy design

Date: 2026-12-28. สถานะ: อนุมัติและแก้ข้อความใน frontend แล้ว

## เป้าหมาย

ปรับข้อความในระบบทั้งภาษาไทยและภาษาอังกฤษให้เป็นทางการและใช้คำเดียวกันทั้งระบบ ข้อความมี 782 คีย์ต่อภาษา ร่างนี้เปลี่ยน 436 คีย์ (อังกฤษ 269 ข้อความ ไทย 401 ข้อความ) คีย์ที่เหลือเป็นทางการอยู่แล้วและแสดงไว้ท้ายเอกสาร

## หลักการใช้ภาษา

- ข้อผิดพลาดและคำแนะนำเป็นประโยคสมบูรณ์ ใช้ "กรุณา" และ "Please" ส่วนปุ่มและป้ายสถานะยังสั้น
- ใช้ "ไม่สามารถ...ได้" แทน "...ไม่ได้" ใช้ "หาก" แทน "ถ้า" และใช้ "ด้วยตนเอง" แทน "เอง"
- ใช้ "เข้าสู่ระบบ" คำเดียว แทนการสลับกับ "ลงชื่อเข้าใช้"
- ใช้ "โหลดข้อมูลใหม่" แทน "รีเฟรช" ใช้ "ซิงโครไนซ์" แทน "ซิงก์" และใช้ "งาน" แทน "task"
- คงคำเทคนิคของ Git เป็นภาษาอังกฤษ เช่น branch, commit, merge, pull request, repository และ CI
- เรียกผู้ใช้ว่า "คุณ"

## สถานะของงานและ branch

| ที่ใช้ | English เดิม | English ใหม่ | ไทยเดิม | ไทยใหม่ |
| --- | --- | --- | --- | --- |
| `status.todo` | To do | To do | ต้องทำ | รอดำเนินการ |
| `status.in_progress` | In progress | In progress | กำลังทำ | กำลังดำเนินการ |
| `status.merged` | Merged | Merged | Merge แล้ว | Merge แล้ว |
| `status.done` | Done | Completed | เสร็จแล้ว | เสร็จสิ้น |
| `branchState.none` | No commits yet | No commits yet | ยังไม่มี commit | ยังไม่มี commit |
| `branchState.commits` | Has commits | In development | มี commit แล้ว | กำลังพัฒนา |
| `branchState.open` | PR #{number} open | PR #{number} open | PR #{number} เปิดอยู่ | PR #{number} เปิดอยู่ |
| `branchState.closed` | PR closed | PR closed | PR ปิดแล้ว | PR ปิดแล้ว |
| `branchState.merged` | Merged | Merged | Merge แล้ว | Merge แล้ว |
| `branchState.waiting` | CI running | CI running | CI กำลังทำงาน | กำลังตรวจสอบ CI |
| `branchState.failed` | CI failed | CI failed | CI ไม่ผ่าน | CI ไม่ผ่าน |

"Has commits" หมายถึง branch ที่ push commit แล้วแต่ยังไม่มี pull request ร่างใช้ "กำลังพัฒนา / In development" เพราะ "กำลังทำงาน" ซ้ำกับข้อความ CI เดิม ("CI กำลังทำงาน") และใกล้กับสถานะงาน "กำลังดำเนินการ" ส่วน "ยังไม่มี commit" คงเดิม เพราะระบบมองไม่เห็น commit ที่ยังไม่ได้ push จึงสรุปว่ายังไม่เริ่มงานไม่ได้

## แนวทาง

1. แก้เฉพาะค่าใน `en.ts` และ `th.ts` (แนะนำ) ไม่กระทบคีย์ API หรือฐานข้อมูล ข้อความอังกฤษ `api.*` และ `branchDlg.error.ai*` ต้องคงเดิม เพราะต้องตรงกับข้อความที่ backend ส่งมาทุกตัวอักษร ฝั่งไทยปรับได้
2. แก้ข้อความอังกฤษใน Go ด้วย จะเป็นทางการครบทุกข้อความ แต่ต้องแก้ backend และ deploy สองฝั่งพร้อมกัน

## นอก catalog

- คำอธิบายหน้าเว็บใน `frontend/src/app/layout.tsx`: "Developer workspace foundation" → "Task management with GitHub integration for development teams"
- ข้อความทดสอบ Discord และ Slack ใน `backend/internal/notify/sender.go` เป็นทางการพอแล้ว จึงคงเดิม

## ผลกระทบ

- test อย่างน้อย 28 ไฟล์อ้างข้อความอังกฤษเดิมแบบตรงตัว ต้องแก้ข้อความที่คาดหวังให้ตรงกับร่างที่อนุมัติ โดยไม่เปลี่ยนสิ่งที่ test ตรวจ
- ข้อความยาวขึ้น ต้องตรวจหน้าจอที่ความกว้าง 360, 390 และ 1280 px ทั้งสองภาษา

## ร่างข้อความที่เปลี่ยน

### เมนู เข้าสู่ระบบ และข้อความทั่วไป (เปลี่ยน 35 จาก 75)

| Key | English | ไทย |
| --- | --- | --- |
| `theme.switch` | Switch between light and dark<br>→ **Switch between light and dark themes** | สลับระหว่างโหมดสว่างและโหมดมืด<br>→ **สลับระหว่างธีมสว่างและธีมมืด** |
| `nav.board` | Project board<br>_(คงเดิม)_ | บอร์ดโปรเจกต์<br>→ **บอร์ดโครงการ** |
| `nav.settings` | Settings<br>_(คงเดิม)_ | ตั้งค่า<br>→ **การตั้งค่า** |
| `nav.toggleSidebar` | Toggle sidebar<br>→ **Show or hide sidebar** | ซ่อน/แสดงแถบด้านข้าง<br>→ **แสดงหรือซ่อนแถบด้านข้าง** |
| `login.description` | Sign in to your workspace with GitHub.<br>_(คงเดิม)_ | ลงชื่อเข้าใช้พื้นที่ทำงานด้วย GitHub<br>→ **เข้าสู่ระบบพื้นที่ทำงานด้วยบัญชี GitHub** |
| `login.newUser` | New to Refline? Your account is created automatically on first sign-in.<br>→ **First time using Refline? Your account will be created automatically when you first sign in.** | ใช้ Refline ครั้งแรก? ระบบจะสร้างบัญชีให้อัตโนมัติเมื่อลงชื่อเข้าใช้ครั้งแรก<br>→ **หากใช้งาน Refline เป็นครั้งแรก ระบบจะสร้างบัญชีให้โดยอัตโนมัติเมื่อเข้าสู่ระบบ** |
| `login.error.oauth_denied` | GitHub sign-in was cancelled. You can try again.<br>→ **The GitHub sign-in was cancelled. Please try again.** | ยกเลิกการลงชื่อเข้าใช้ GitHub แล้ว คุณลองใหม่ได้อีกครั้ง<br>→ **การเข้าสู่ระบบด้วย GitHub ถูกยกเลิก กรุณาลองใหม่อีกครั้ง** |
| `login.error.oauth_expired` | Your sign-in request is invalid or has expired. Please try again.<br>_(คงเดิม)_ | คำขอลงชื่อเข้าใช้ไม่ถูกต้องหรือหมดอายุ กรุณาลองใหม่<br>→ **คำขอเข้าสู่ระบบไม่ถูกต้องหรือหมดอายุ กรุณาลองใหม่อีกครั้ง** |
| `login.error.oauth_failed` | GitHub sign-in is temporarily unavailable. Please try again shortly.<br>→ **GitHub sign-in is temporarily unavailable. Please try again later.** | ขณะนี้ลงชื่อเข้าใช้ GitHub ไม่ได้ชั่วคราว กรุณาลองใหม่อีกครั้งในอีกสักครู่<br>→ **ไม่สามารถเข้าสู่ระบบด้วย GitHub ได้ชั่วคราว กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `common.retry` | Retry<br>_(คงเดิม)_ | ลองใหม่<br>→ **ลองใหม่อีกครั้ง** |
| `common.signIn` | Sign in<br>_(คงเดิม)_ | ลงชื่อเข้าใช้<br>→ **เข้าสู่ระบบ** |
| `common.loadMore` | Load more<br>_(คงเดิม)_ | โหลดเพิ่ม<br>→ **โหลดเพิ่มเติม** |
| `common.working` | Working…<br>→ **Processing…** | กำลังดำเนินการ…<br>_(คงเดิม)_ |
| `common.remove` | Remove<br>_(คงเดิม)_ | ลบออก<br>→ **นำออก** |
| `common.more` | {count} more<br>_(คงเดิม)_ | อีก {count}<br>→ **อีก {count} รายการ** |
| `error.generic` | Something went wrong. Please try again.<br>→ **An error occurred. Please try again.** | เกิดข้อผิดพลาดบางอย่าง กรุณาลองใหม่อีกครั้ง<br>→ **เกิดข้อผิดพลาด กรุณาลองใหม่อีกครั้ง** |
| `error.network` | Could not reach Refline. Check your connection and try again.<br>→ **Unable to connect to Refline. Please check your connection and try again.** | เชื่อมต่อ Refline ไม่ได้ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองใหม่อีกครั้ง<br>→ **ไม่สามารถเชื่อมต่อ Refline ได้ กรุณาตรวจสอบการเชื่อมต่ออินเทอร์เน็ตแล้วลองใหม่อีกครั้ง** |
| `unavailable.title` | Unable to load your workspace<br>_(คงเดิม)_ | โหลดพื้นที่ทำงานของคุณไม่ได้<br>→ **ไม่สามารถโหลดพื้นที่ทำงานของคุณได้** |
| `unavailable.limited` | You sent too many requests. Wait a minute, then try again.<br>→ **Too many requests were sent. Please wait one minute and try again.** | คุณส่งคำขอมากเกินไป กรุณารอ 1 นาทีแล้วลองใหม่<br>→ **มีการส่งคำขอมากเกินกำหนด กรุณารอ 1 นาทีแล้วลองใหม่อีกครั้ง** |
| `notFound.title` | Page not found<br>_(คงเดิม)_ | ไม่พบหน้านี้<br>→ **ไม่พบหน้าที่ต้องการ** |
| `notFound.body` | The page may have moved, or the link is incomplete.<br>→ **The page may have been moved, or the link may be incomplete.** | หน้านี้อาจถูกย้าย หรือลิงก์ไม่สมบูรณ์<br>→ **หน้านี้อาจถูกย้าย หรือลิงก์อาจไม่สมบูรณ์** |
| `notFound.back` | Back to workspaces<br>→ **Return to workspaces** | กลับไปที่พื้นที่ทำงาน<br>→ **กลับไปยังพื้นที่ทำงาน** |
| `errorPage.title` | This page stopped working<br>→ **This page encountered an error** | หน้านี้หยุดทำงาน<br>→ **เกิดข้อผิดพลาดในการแสดงหน้านี้** |
| `errorPage.body` | Try again. If it keeps happening, go back to your workspaces.<br>→ **Please try again. If the problem persists, return to your workspaces.** | กรุณาลองใหม่อีกครั้ง หากยังเกิดขึ้นอีก ให้กลับไปที่พื้นที่ทำงานของคุณ<br>→ **กรุณาลองใหม่อีกครั้ง หากยังพบปัญหา กรุณากลับไปยังพื้นที่ทำงานของคุณ** |
| `validation.workspaceName` | Enter a workspace name<br>→ **Please enter a workspace name** | กรอกชื่อพื้นที่ทำงาน<br>→ **กรุณาระบุชื่อพื้นที่ทำงาน** |
| `validation.branchTemplate` | Use {slug} with {type} or {task_number}, each once, separated by -, _ or /. Other text can use a-z and 0-9.<br>→ **Use {slug} together with {type} or {task_number}. Each may appear once, separated by -, _ or /. Other text may contain only a-z and 0-9.** | ใช้ {slug} คู่กับ {type} หรือ {task_number} อย่างละครั้ง คั่นด้วย - _ หรือ / ข้อความอื่นใช้ได้เฉพาะ a-z และ 0-9<br>→ **กรุณาใช้ {slug} ร่วมกับ {type} หรือ {task_number} อย่างละหนึ่งครั้ง คั่นด้วย - _ หรือ / ข้อความอื่นใช้ได้เฉพาะ a-z และ 0-9** |
| `validation.selectRepository` | Select a GitHub repository<br>→ **Please select a GitHub repository** | เลือก GitHub repository<br>→ **กรุณาเลือก GitHub repository** |
| `discard.question` | Discard unsaved changes?<br>→ **Do you want to discard your unsaved changes?** | ทิ้งการแก้ไขที่ยังไม่ได้บันทึก?<br>→ **ต้องการละทิ้งการแก้ไขที่ยังไม่ได้บันทึกหรือไม่** |
| `discard.keepEditing` | Keep editing<br>→ **Continue editing** | แก้ไขต่อ<br>→ **ดำเนินการแก้ไขต่อ** |
| `discard.confirm` | Discard<br>→ **Discard changes** | ทิ้ง<br>→ **ละทิ้งการแก้ไข** |
| `validation.githubUsername` | Enter a GitHub username<br>→ **Please enter a GitHub username** | กรอกชื่อผู้ใช้ GitHub<br>→ **กรุณาระบุชื่อผู้ใช้ GitHub** |
| `validation.githubUsernameInvalid` | Enter a valid GitHub username<br>→ **Please enter a valid GitHub username** | ชื่อผู้ใช้ GitHub ไม่ถูกต้อง<br>→ **กรุณาระบุชื่อผู้ใช้ GitHub ที่ถูกต้อง** |
| `common.refresh` | Refresh<br>_(คงเดิม)_ | รีเฟรช<br>→ **โหลดข้อมูลใหม่** |
| `validation.title` | Enter a title<br>→ **Please enter a title** | กรอกหัวข้อ<br>→ **กรุณาระบุหัวข้อ** |
| `validation.taskType` | Select a task type.<br>→ **Please select a task type.** | เลือกประเภทงาน<br>→ **กรุณาเลือกประเภทงาน** |

### ข้อผิดพลาดจาก API (เปลี่ยน 49 จาก 72)

| Key | English | ไทย |
| --- | --- | --- |
| `api.invalidBody` | Invalid request body<br>_(คงเดิม)_ | ข้อมูลที่ส่งไม่ถูกต้องหรือใหญ่เกินไป<br>→ **ข้อมูลที่ส่งไม่ถูกต้องหรือมีขนาดใหญ่เกินกำหนด** |
| `api.queryTooLarge` | Request query too large<br>_(คงเดิม)_ | เงื่อนไขการค้นหายาวเกินไป<br>→ **เงื่อนไขการค้นหายาวเกินกำหนด** |
| `api.clientAddress` | Client address unavailable<br>_(คงเดิม)_ | ตรวจสอบที่อยู่เครือข่ายของคุณไม่ได้<br>→ **ไม่สามารถตรวจสอบที่อยู่เครือข่ายของคุณได้** |
| `api.authenticationRequired` | Authentication required<br>_(คงเดิม)_ | กรุณาเข้าสู่ระบบก่อน<br>→ **กรุณาเข้าสู่ระบบก่อนดำเนินการ** |
| `api.differentUser` | Signed in as a different user<br>_(คงเดิม)_ | ขณะนี้เข้าสู่ระบบด้วยผู้ใช้อื่น<br>→ **ขณะนี้เข้าสู่ระบบด้วยบัญชีผู้ใช้อื่น** |
| `api.invalidOrigin` | Invalid request origin or CSRF token<br>_(คงเดิม)_ | ยืนยันคำขอไม่ได้ กรุณาโหลดหน้านี้ใหม่แล้วลองอีกครั้ง<br>→ **ไม่สามารถยืนยันคำขอได้ กรุณาโหลดหน้านี้ใหม่แล้วลองอีกครั้ง** |
| `api.permissionDenied` | Permission denied<br>_(คงเดิม)_ | คุณไม่มีสิทธิ์ทำรายการนี้<br>→ **คุณไม่มีสิทธิ์ดำเนินการนี้** |
| `api.workspacePermissionDenied` | Workspace permission denied<br>_(คงเดิม)_ | คุณไม่มีสิทธิ์ทำรายการนี้ในพื้นที่ทำงาน<br>→ **คุณไม่มีสิทธิ์ดำเนินการนี้ในพื้นที่ทำงาน** |
| `api.discoveryDenied` | GitHub denied repository discovery. Sign in using the Refline GitHub App and check its installation and repository access.<br>_(คงเดิม)_ | GitHub ไม่อนุญาตให้ค้นหา repository กรุณาเข้าสู่ระบบผ่าน Refline GitHub App และตรวจสอบการติดตั้งกับสิทธิ์เข้าถึง repository<br>→ **GitHub ไม่อนุญาตให้ค้นหา repository กรุณาเข้าสู่ระบบผ่าน Refline GitHub App และตรวจสอบการติดตั้งรวมถึงสิทธิ์เข้าถึง repository** |
| `api.methodNotAllowed` | Method not allowed<br>_(คงเดิม)_ | ไม่รองรับการทำรายการนี้<br>→ **ระบบไม่รองรับการดำเนินการนี้** |
| `api.githubRateLimited` | GitHub is limiting requests. Try again later<br>_(คงเดิม)_ | GitHub จำกัดจำนวนคำขออยู่ กรุณาลองใหม่ภายหลัง<br>→ **GitHub จำกัดจำนวนคำขอในขณะนี้ กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `api.rateLimited` | Try again later<br>_(คงเดิม)_ | มีคำขอมากเกินไป กรุณาลองใหม่ภายหลัง<br>→ **มีคำขอมากเกินกำหนด กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `api.githubUnavailable` | GitHub is unavailable. Try again later<br>_(คงเดิม)_ | เชื่อมต่อ GitHub ไม่ได้ กรุณาลองใหม่ภายหลัง<br>→ **ไม่สามารถเชื่อมต่อ GitHub ได้ กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `api.apiUnavailable` | API unavailable<br>_(คงเดิม)_ | เชื่อมต่อระบบไม่ได้ กรุณาลองใหม่อีกครั้ง<br>→ **ไม่สามารถเชื่อมต่อระบบได้ กรุณาลองใหม่อีกครั้ง** |
| `api.branchReserved` | This branch name already has a recorded operation<br>_(คงเดิม)_ | ชื่อ branch นี้ถูกใช้สร้างไปแล้ว กรุณาใช้ชื่ออื่น<br>→ **ชื่อ branch นี้มีประวัติการใช้งานแล้ว กรุณาใช้ชื่ออื่น** |
| `api.baseUnavailable` | Choose an existing base branch<br>_(คงเดิม)_ | กรุณาเลือก base branch ที่มีอยู่<br>→ **กรุณาเลือก base branch ที่มีอยู่ในระบบ** |
| `api.commitsNotInBase` | The branch has commits that are not in its base branch<br>_(คงเดิม)_ | branch นี้มี commit ที่ไม่อยู่ใน base branch<br>→ **branch นี้มี commit ที่ไม่ได้อยู่ใน base branch** |
| `api.branchChanged` | The branch changed. Review its commits again<br>_(คงเดิม)_ | branch นี้เปลี่ยนไป กรุณาตรวจ commit อีกครั้ง<br>→ **branch นี้มีการเปลี่ยนแปลง กรุณาตรวจสอบ commit อีกครั้ง** |
| `api.branchExistsOnGithub` | GitHub already has a branch with this name at another commit<br>_(คงเดิม)_ | GitHub มี branch ชื่อนี้ที่ commit อื่นอยู่แล้ว<br>→ **มี branch ชื่อนี้บน GitHub อยู่แล้ว โดยอ้างอิง commit อื่น** |
| `api.defaultBranch` | The default branch of the repository cannot be deleted<br>_(คงเดิม)_ | ลบ default branch ของ repository ไม่ได้<br>→ **ไม่สามารถลบ default branch ของ repository ได้** |
| `api.branchInUse` | An open pull request uses this branch<br>_(คงเดิม)_ | มี pull request ที่เปิดอยู่ใช้ branch นี้<br>→ **branch นี้ถูกใช้งานโดย pull request ที่เปิดอยู่** |
| `api.branchNotReady` | The branch is not available on GitHub<br>_(คงเดิม)_ | ไม่มี branch นี้บน GitHub<br>→ **branch นี้ไม่พร้อมใช้งานบน GitHub** |
| `api.nothingToMerge` | The branch has no commits to merge<br>_(คงเดิม)_ | branch นี้ไม่มี commit ให้ merge<br>→ **branch นี้ไม่มี commit ที่ต้อง merge** |
| `api.headChanged` | The branch has new commits. Review the changes again<br>_(คงเดิม)_ | branch นี้มี commit ใหม่ กรุณาตรวจการเปลี่ยนแปลงอีกครั้ง<br>→ **branch นี้มี commit ใหม่ กรุณาตรวจสอบการเปลี่ยนแปลงอีกครั้ง** |
| `api.mergeabilityUnknown` | GitHub is still checking for conflicts. Try again shortly<br>_(คงเดิม)_ | GitHub ยังตรวจ conflict ไม่เสร็จ กรุณาลองใหม่ในอีกสักครู่<br>→ **GitHub อยู่ระหว่างตรวจสอบ conflict กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `api.mergeMethod` | The repository does not allow this merge method<br>_(คงเดิม)_ | repository นี้ไม่อนุญาตวิธี merge นี้<br>→ **repository นี้ไม่อนุญาตให้ใช้วิธี merge ที่เลือก** |
| `api.actionInProgress` | Another operation on this branch has no confirmed result yet<br>_(คงเดิม)_ | การทำรายการก่อนหน้ากับ branch นี้ยังไม่มีผลยืนยัน<br>→ **การดำเนินการก่อนหน้ากับ branch นี้ยังไม่ได้รับการยืนยันผล** |
| `api.pullPermission` | GitHub denied access to pull requests. The Refline GitHub App may need an updated permission approval<br>_(คงเดิม)_ | GitHub ไม่อนุญาตให้เข้าถึง pull request อาจต้องอนุมัติสิทธิ์ใหม่ให้ Refline GitHub App<br>→ **GitHub ไม่อนุญาตให้เข้าถึง pull request โดย Refline GitHub App อาจต้องได้รับการอนุมัติสิทธิ์เพิ่มเติม** |
| `api.namingChanged` | Task or naming settings changed. Refresh and try again<br>_(คงเดิม)_ | งานหรือการตั้งชื่อ branch มีการเปลี่ยนแปลง กรุณาโหลดใหม่แล้วลองอีกครั้ง<br>→ **ข้อมูลงานหรือการตั้งค่าชื่อ branch มีการเปลี่ยนแปลง กรุณาโหลดข้อมูลใหม่แล้วลองอีกครั้ง** |
| `api.namingTemplate` | Update the workspace branch naming template before generating a name<br>_(คงเดิม)_ | กรุณาแก้รูปแบบชื่อ branch ของพื้นที่ทำงานก่อนสร้างชื่อ<br>→ **กรุณาแก้ไขรูปแบบชื่อ branch ของพื้นที่ทำงานก่อนสร้างชื่อ** |
| `api.inviteKeyMismatch` | This request key was already used with different details<br>_(คงเดิม)_ | คำขอนี้เคยส่งด้วยข้อมูลอื่นแล้ว กรุณาปิดหน้าต่างแล้วเริ่มใหม่<br>→ **คำขอนี้เคยถูกส่งด้วยข้อมูลอื่น กรุณาปิดหน้าต่างแล้วเริ่มใหม่** |
| `api.invitationPending` | This user already has a pending invitation<br>_(คงเดิม)_ | ผู้ใช้นี้มีคำเชิญที่รอตอบรับอยู่แล้ว<br>→ **ผู้ใช้นี้มีคำเชิญที่รอการตอบรับอยู่แล้ว** |
| `api.invitationNotPending` | This invitation is no longer pending<br>_(คงเดิม)_ | คำเชิญนี้ไม่ได้รอตอบรับแล้ว<br>→ **คำเชิญนี้ไม่อยู่ในสถานะรอการตอบรับแล้ว** |
| `api.inviterNotAuthorized` | The person who sent this invitation can no longer grant this role. Ask for a new invitation<br>_(คงเดิม)_ | ผู้ส่งคำเชิญนี้ไม่มีสิทธิ์ให้บทบาทนี้แล้ว กรุณาขอคำเชิญใหม่<br>→ **ผู้ส่งคำเชิญไม่มีสิทธิ์กำหนดบทบาทนี้แล้ว กรุณาขอคำเชิญใหม่** |
| `api.acceptOnGithub` | Accept the repository invitations on GitHub first, then try again. If access was not granted, ask for a new invitation<br>_(คงเดิม)_ | กรุณาตอบรับคำเชิญ repository บน GitHub ก่อน แล้วลองอีกครั้ง หากยังไม่ได้รับสิทธิ์ กรุณาขอคำเชิญใหม่<br>→ **กรุณาตอบรับคำเชิญ repository บน GitHub ก่อน แล้วลองใหม่อีกครั้ง หากยังไม่ได้รับสิทธิ์ กรุณาขอคำเชิญใหม่** |
| `api.selectedNotConnected` | A selected repository is not connected<br>_(คงเดิม)_ | repository ที่เลือกบางรายการไม่ได้เชื่อมต่ออยู่<br>→ **repository ที่เลือกบางรายการยังไม่ได้เชื่อมต่อ** |
| `api.identityChanged` | This GitHub username now belongs to a different account<br>_(คงเดิม)_ | ชื่อผู้ใช้ GitHub นี้เป็นของบัญชีอื่นแล้ว<br>→ **ปัจจุบันชื่อผู้ใช้ GitHub นี้เป็นของบัญชีอื่น** |
| `api.repositoryAdmin` | You need admin access on GitHub to every selected repository<br>_(คงเดิม)_ | คุณต้องมีสิทธิ์ admin บน GitHub ในทุก repository ที่เลือก<br>→ **คุณต้องมีสิทธิ์ผู้ดูแลระบบ (admin) บน GitHub ในทุก repository ที่เลือก** |
| `api.tooManyCollaborators` | The repository has too many collaborators to synchronize safely<br>_(คงเดิม)_ | repository นี้มีผู้ร่วมงานมากเกินกว่าจะซิงก์ได้อย่างปลอดภัย<br>→ **repository นี้มีผู้ร่วมงานเกินจำนวนที่สามารถซิงโครไนซ์ได้อย่างปลอดภัย** |
| `api.alreadyManaged` | Workspace membership is already managed by GitHub<br>_(คงเดิม)_ | สมาชิกของพื้นที่ทำงานนี้จัดการผ่าน GitHub อยู่แล้ว<br>→ **สมาชิกของพื้นที่ทำงานนี้ได้รับการจัดการผ่าน GitHub อยู่แล้ว** |
| `api.connectBeforeManaging` | Connect a repository before enabling GitHub management<br>_(คงเดิม)_ | กรุณาเชื่อมต่อ repository ก่อนเปิดการจัดการผ่าน GitHub<br>→ **กรุณาเชื่อมต่อ repository ก่อนเปิดใช้การจัดการผ่าน GitHub** |
| `api.repositoryChanged` | Repository state changed. Refresh and try again<br>_(คงเดิม)_ | สถานะของ repository เปลี่ยนไป กรุณาโหลดใหม่แล้วลองอีกครั้ง<br>→ **สถานะของ repository มีการเปลี่ยนแปลง กรุณาโหลดข้อมูลใหม่แล้วลองอีกครั้ง** |
| `api.repositoryNotConnected` | Repository is not connected<br>_(คงเดิม)_ | repository นี้ไม่ได้เชื่อมต่ออยู่<br>→ **repository นี้ยังไม่ได้เชื่อมต่อ** |
| `api.repositoryBound` | This workspace is already bound to a repository. Create a separate workspace for another repository.<br>_(คงเดิม)_ | พื้นที่ทำงานนี้ผูกกับ repository อยู่แล้ว กรุณาสร้างพื้นที่ทำงานใหม่สำหรับ repository อื่น<br>→ **พื้นที่ทำงานนี้เชื่อมโยงกับ repository อยู่แล้ว กรุณาสร้างพื้นที่ทำงานใหม่สำหรับ repository อื่น** |
| `api.installationTooLarge` | Limit the GitHub App installation to selected repositories and try again<br>_(คงเดิม)_ | กรุณาจำกัดการติดตั้ง GitHub App ให้เหลือเฉพาะ repository ที่เลือก แล้วลองอีกครั้ง<br>→ **กรุณาจำกัดการติดตั้ง GitHub App เฉพาะ repository ที่เลือก แล้วลองใหม่อีกครั้ง** |
| `api.managedNeedsRepository` | A GitHub-managed workspace needs at least one connected repository<br>_(คงเดิม)_ | พื้นที่ทำงานที่จัดการผ่าน GitHub ต้องเชื่อมต่ออย่างน้อยหนึ่ง repository<br>→ **พื้นที่ทำงานที่จัดการผ่าน GitHub ต้องเชื่อมต่อ repository อย่างน้อยหนึ่งรายการ** |
| `api.taskChanged` | Task changed. Refresh and try again<br>_(คงเดิม)_ | งานนี้มีการเปลี่ยนแปลง กรุณาโหลดใหม่แล้วลองอีกครั้ง<br>→ **งานนี้มีการเปลี่ยนแปลง กรุณาโหลดข้อมูลใหม่แล้วลองอีกครั้ง** |
| `api.boardChanged` | Board changed. Refresh and try again<br>_(คงเดิม)_ | บอร์ดมีการเปลี่ยนแปลง กรุณาโหลดใหม่แล้วลองอีกครั้ง<br>→ **บอร์ดมีการเปลี่ยนแปลง กรุณาโหลดข้อมูลใหม่แล้วลองอีกครั้ง** |
| `api.repositoryInactive` | Repository is not active. Move the task to an active repository first<br>_(คงเดิม)_ | repository นี้ไม่พร้อมใช้งาน กรุณาย้ายงานไปยัง repository ที่ใช้งานได้ก่อน<br>→ **repository นี้ไม่พร้อมใช้งาน กรุณาย้ายงานไปยัง repository ที่พร้อมใช้งานก่อน** |

### พื้นที่ทำงานและการตั้งค่า (เปลี่ยน 23 จาก 67)

| Key | English | ไทย |
| --- | --- | --- |
| `workspaces.loadFailed` | Unable to load workspaces.<br>_(คงเดิม)_ | โหลดพื้นที่ทำงานไม่ได้<br>→ **ไม่สามารถโหลดพื้นที่ทำงานได้** |
| `workspaces.incomplete` | Some workspaces could not be checked on GitHub, so they are not shown. Try again in a moment.<br>→ **Some workspaces could not be verified on GitHub and are not shown. Please try again later.** | ตรวจสอบบางพื้นที่ทำงานบน GitHub ไม่ได้ จึงยังไม่แสดง ลองใหม่อีกครั้งในอีกสักครู่<br>→ **ไม่สามารถตรวจสอบพื้นที่ทำงานบางรายการบน GitHub ได้ จึงไม่แสดงรายการดังกล่าว กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `workspaces.empty.body` | Create a workspace to start organizing your team.<br>→ **Create a workspace to organize your team's work.** | สร้างพื้นที่ทำงานเพื่อเริ่มจัดระเบียบทีมของคุณ<br>→ **สร้างพื้นที่ทำงานเพื่อเริ่มจัดการงานของทีม** |
| `workspaces.noMatch` | No loaded workspace matches.<br>→ **No matching workspaces among those loaded.** | ไม่พบพื้นที่ทำงานที่ตรงกัน<br>→ **ไม่พบพื้นที่ทำงานที่ตรงกับเงื่อนไขในรายการที่โหลดแล้ว** |
| `workspaces.expired.body` | Sign in again to continue.<br>→ **Please sign in again to continue.** | ลงชื่อเข้าใช้อีกครั้งเพื่อดำเนินการต่อ<br>→ **กรุณาเข้าสู่ระบบอีกครั้งเพื่อดำเนินการต่อ** |
| `workspaces.create.choose` | Choose repository<br>→ **Select repository** | เลือก repository<br>_(คงเดิม)_ |
| `workspaces.create.install` | Install the GitHub App on a repository you administer, then return to Refline.<br>→ **Install the GitHub App on a repository that you administer, then return to Refline.** | ติดตั้ง GitHub App บน repository ที่คุณเป็นผู้ดูแล แล้วกลับมาที่ Refline<br>→ **กรุณาติดตั้ง GitHub App บน repository ที่คุณเป็นผู้ดูแล แล้วกลับมายัง Refline** |
| `workspaces.create.repositoryHelp` | The workspace stays with this repository.<br>→ **The workspace will be permanently linked to this repository.** | พื้นที่ทำงานจะผูกกับ repository นี้ถาวร<br>→ **พื้นที่ทำงานจะเชื่อมโยงกับ repository นี้อย่างถาวร** |
| `workspaces.create.sync` | Members sync automatically from the connected repository's collaborators and teams.<br>→ **Members are synchronized automatically with the collaborators and teams of the connected repository.** | สมาชิกจะซิงก์อัตโนมัติจาก collaborator และทีมของ repository ที่เชื่อมต่อ<br>→ **ระบบจะซิงโครไนซ์สมาชิกจากผู้ร่วมงานและทีมของ repository ที่เชื่อมต่อโดยอัตโนมัติ** |
| `workspaces.create.unavailableRepository` | Select an available GitHub repository<br>→ **Please select an available GitHub repository** | เลือก GitHub repository ที่ใช้งานได้<br>→ **กรุณาเลือก GitHub repository ที่พร้อมใช้งาน** |
| `workspaces.lastOpened` | Last opened {time}<br>_(คงเดิม)_ | เปิดล่าสุด {time}<br>→ **เปิดล่าสุดเมื่อ {time}** |
| `count.member.one` | {count} member<br>_(คงเดิม)_ | {count} สมาชิก<br>→ **สมาชิก {count} คน** |
| `count.member.many` | {count} members<br>_(คงเดิม)_ | {count} สมาชิก<br>→ **สมาชิก {count} คน** |
| `details.expired` | Session expired. Sign in again to continue.<br>→ **Your session has expired. Please sign in again to continue.** | เซสชันหมดอายุ ลงชื่อเข้าใช้อีกครั้งเพื่อดำเนินการต่อ<br>→ **เซสชันหมดอายุ กรุณาเข้าสู่ระบบอีกครั้งเพื่อดำเนินการต่อ** |
| `details.deleteConfirm` | Delete {name} from Refline? Tasks and activity history will be retained.<br>→ **Do you want to delete {name} from Refline? Tasks and activity history will be retained.** | ลบ {name} ออกจาก Refline? งานและประวัติกิจกรรมจะยังถูกเก็บไว้<br>→ **ต้องการลบ {name} ออกจาก Refline หรือไม่ ระบบจะยังคงเก็บงานและประวัติกิจกรรมไว้** |
| `workspace.membersGroup` | Workspace members<br>_(คงเดิม)_ | สมาชิกพื้นที่ทำงาน<br>→ **สมาชิกของพื้นที่ทำงาน** |
| `workspace.moreMembers` | {count} more members, open Members<br>→ **{count} more members. Open the Members page.** | อีก {count} คน เปิดหน้าสมาชิก<br>→ **สมาชิกอีก {count} คน เปิดหน้าสมาชิก** |
| `settings.workspaceNameHelp` | The name of your workspace.<br>→ **The display name of your workspace.** | ชื่อของพื้นที่ทำงานคุณ<br>→ **ชื่อที่ใช้แสดงสำหรับพื้นที่ทำงานของคุณ** |
| `settings.branchTemplateHelp` | Used when Refline suggests a branch name. Placeholders: {placeholders}<br>→ **Applied when Refline suggests a branch name. Available placeholders: {placeholders}** | ใช้เมื่อ Refline เสนอชื่อ branch ตัวแปรที่ใช้ได้: {placeholders}<br>→ **ใช้เมื่อ Refline เสนอชื่อ branch ตัวแปรที่รองรับ: {placeholders}** |
| `settings.onlyAdmins` | Only owners and admins can change these settings.<br>→ **Only owners and admins may change these settings.** | เฉพาะเจ้าของและผู้ดูแลเท่านั้นที่เปลี่ยนการตั้งค่านี้ได้<br>→ **เฉพาะเจ้าของและผู้ดูแลเท่านั้นที่สามารถเปลี่ยนการตั้งค่านี้ได้** |
| `settings.appearance.intro` | Choose how Refline looks for you. This is saved right away.<br>→ **Select the appearance of Refline. Changes are saved immediately.** | เลือกรูปลักษณ์ของ Refline ระบบจะบันทึกทันที<br>→ **เลือกรูปแบบการแสดงผลของ Refline ระบบจะบันทึกการเปลี่ยนแปลงทันที** |
| `settings.profile.intro` | Your profile comes from your GitHub account.<br>→ **Your profile information is provided by your GitHub account.** | โปรไฟล์ของคุณมาจากบัญชี GitHub<br>→ **ข้อมูลโปรไฟล์ของคุณมาจากบัญชี GitHub** |
| `settings.account.intro` | You sign in to Refline with GitHub.<br>→ **You are signed in to Refline with your GitHub account.** | คุณลงชื่อเข้าใช้ Refline ด้วย GitHub<br>→ **คุณเข้าสู่ระบบ Refline ด้วยบัญชี GitHub** |

### สมาชิกและคำเชิญ (เปลี่ยน 57 จาก 98)

| Key | English | ไทย |
| --- | --- | --- |
| `role.member.hint` | Works on tasks and branches<br>→ **Manages tasks and branches** | ทำงานกับงานและ branch<br>→ **จัดการงานและ branch** |
| `role.viewer` | Viewer<br>_(คงเดิม)_ | ผู้ชม<br>→ **ผู้เข้าชม** |
| `role.viewer.hint` | Can read everything<br>→ **Has read-only access to all content** | อ่านได้ทุกอย่าง<br>→ **เข้าถึงข้อมูลทั้งหมดแบบอ่านอย่างเดียว** |
| `inviteStatus.pending` | Pending<br>_(คงเดิม)_ | รอดำเนินการ<br>→ **รอการตอบรับ** |
| `inviteStatus.accepted` | Accepted<br>_(คงเดิม)_ | ยอมรับแล้ว<br>→ **ตอบรับแล้ว** |
| `access.pending` | Waiting for GitHub<br>→ **Awaiting GitHub** | รอ GitHub<br>→ **รอการยืนยันจาก GitHub** |
| `access.failed` | Not granted<br>→ **Access not granted** | ไม่ได้รับสิทธิ์<br>_(คงเดิม)_ |
| `members.noMatch` | No loaded member matches.<br>→ **No matching members among those loaded.** | ไม่พบสมาชิกที่ตรงกัน<br>→ **ไม่พบสมาชิกที่ตรงกับเงื่อนไขในรายการที่โหลดแล้ว** |
| `members.signedIn` | Signed in<br>→ **Has signed in** | เคยลงชื่อเข้าใช้แล้ว<br>→ **เคยเข้าสู่ระบบแล้ว** |
| `members.notSignedIn` | Not signed in yet<br>→ **Has not signed in** | ยังไม่เคยลงชื่อเข้าใช้<br>→ **ยังไม่เคยเข้าสู่ระบบ** |
| `members.removeNamed` | Remove {name}<br>_(คงเดิม)_ | ลบ {name} ออก<br>→ **นำ {name} ออก** |
| `members.useGithub` | Use GitHub for membership<br>→ **Manage membership with GitHub** | ใช้ GitHub จัดการสมาชิก<br>→ **จัดการสมาชิกผ่าน GitHub** |
| `members.syncing` | Syncing members…<br>→ **Synchronizing members…** | กำลังซิงก์สมาชิก…<br>→ **กำลังซิงโครไนซ์สมาชิก…** |
| `members.syncAgain` | Try sync again<br>→ **Retry synchronization** | ลองซิงก์อีกครั้ง<br>→ **ซิงโครไนซ์อีกครั้ง** |
| `members.synced` | Members synchronized.<br>→ **Members have been synchronized.** | ซิงก์สมาชิกแล้ว<br>→ **ซิงโครไนซ์สมาชิกเรียบร้อยแล้ว** |
| `members.followsGithub` | Membership and roles follow connected GitHub repositories.<br>→ **Membership and roles are determined by the connected GitHub repositories.** | สมาชิกและบทบาทเป็นไปตาม GitHub repository ที่เชื่อมต่อ<br>→ **สมาชิกและบทบาทกำหนดตาม GitHub repository ที่เชื่อมต่อ** |
| `members.permissions.body` | Owners and admins manage members, repositories and settings. Members work on tasks. Viewers have read-only access.<br>→ **Owners and admins manage members, repositories and settings. Members manage tasks. Viewers have read-only access.** | เจ้าของและผู้ดูแลจัดการสมาชิก repository และการตั้งค่า สมาชิกทำงานกับงานได้ ผู้ชมดูได้อย่างเดียว<br>→ **เจ้าของและผู้ดูแลจัดการสมาชิก repository และการตั้งค่า สมาชิกจัดการงาน ส่วนผู้เข้าชมมีสิทธิ์อ่านอย่างเดียว** |
| `members.remove.title` | Remove member<br>_(คงเดิม)_ | ลบสมาชิก<br>→ **นำสมาชิกออก** |
| `members.remove.message` | {name} will lose access to this workspace. Repository access on GitHub does not change.<br>→ **{name} will lose access to this workspace. Repository access on GitHub will not change.** | {name} จะเสียสิทธิ์เข้าถึงพื้นที่ทำงานนี้ สิทธิ์ใน repository บน GitHub จะไม่เปลี่ยน<br>→ **{name} จะไม่สามารถเข้าถึงพื้นที่ทำงานนี้ได้อีก โดยสิทธิ์เข้าถึง repository บน GitHub จะไม่เปลี่ยนแปลง** |
| `members.removed` | {name} removed<br>→ **{name} has been removed** | ลบ {name} แล้ว<br>→ **นำ {name} ออกแล้ว** |
| `members.roleChanged` | {name} is now {role}<br>→ **The role of {name} has been changed to {role}** | เปลี่ยนบทบาทของ {name} เป็น{role}แล้ว<br>_(คงเดิม)_ |
| `myInvites.hint` | Accept the repository invitations that GitHub sent you first, then join here.<br>→ **Please accept the repository invitations from GitHub before joining the workspace here.** | ตอบรับคำเชิญ repository ที่ GitHub ส่งให้คุณก่อน แล้วจึงเข้าร่วมที่นี่<br>→ **กรุณาตอบรับคำเชิญ repository จาก GitHub ก่อนเข้าร่วมพื้นที่ทำงานที่นี่** |
| `myInvites.meta` | {repositories} · Expires {date}<br>_(คงเดิม)_ | {repositories} · หมดอายุ {date}<br>→ **{repositories} · หมดอายุวันที่ {date}** |
| `myInvites.joined` | You joined the workspace<br>→ **You have joined the workspace** | เข้าร่วมพื้นที่ทำงานแล้ว<br>→ **คุณเข้าร่วมพื้นที่ทำงานเรียบร้อยแล้ว** |
| `invites.none` | No invitations yet.<br>→ **There are no invitations.** | ยังไม่มีคำเชิญ<br>→ **ไม่มีคำเชิญ** |
| `invites.expires` | Expires {date}<br>_(คงเดิม)_ | หมดอายุ {date}<br>→ **หมดอายุวันที่ {date}** |
| `invites.unknownRepository` | Repository not in your list<br>→ **Repository not available to your account** | repository ไม่อยู่ในรายการของคุณ<br>→ **repository นี้ไม่อยู่ในรายการที่คุณเข้าถึงได้** |
| `invites.retryWithdrawal` | Retry withdrawal<br>_(คงเดิม)_ | ลองถอนอีกครั้ง<br>→ **ถอนคำเชิญอีกครั้ง** |
| `invites.retryLabel` | Retry withdrawal of invitation for {name}<br>_(คงเดิม)_ | ลองถอนคำเชิญของ {name} อีกครั้ง<br>→ **ถอนคำเชิญของ {name} อีกครั้ง** |
| `invites.revoke.message` | {name} will not be able to join with this invitation. Open GitHub invitations are withdrawn. Access already granted on GitHub stays.<br>→ **{name} will no longer be able to join with this invitation. Open GitHub invitations will be withdrawn. Access already granted on GitHub will remain.** | {name} จะเข้าร่วมด้วยคำเชิญนี้ไม่ได้ คำเชิญบน GitHub ที่ยังเปิดอยู่จะถูกถอน ส่วนสิทธิ์ที่ให้ไปแล้วบน GitHub จะยังอยู่<br>→ **{name} จะไม่สามารถเข้าร่วมด้วยคำเชิญนี้ได้ ระบบจะถอนคำเชิญบน GitHub ที่ยังเปิดอยู่ ส่วนสิทธิ์ที่ได้รับบน GitHub แล้วจะยังคงอยู่** |
| `invites.revoked` | Invitation for {name} revoked<br>→ **The invitation for {name} has been revoked** | เพิกถอนคำเชิญของ {name} แล้ว<br>_(คงเดิม)_ |
| `invites.revokedUnconfirmed` | Invitation for {name} revoked, but GitHub did not confirm the withdrawal. Retry it from the list.<br>→ **The invitation for {name} has been revoked, but GitHub has not confirmed the withdrawal. Please retry the withdrawal from the list.** | เพิกถอนคำเชิญของ {name} แล้ว แต่ GitHub ยังไม่ยืนยันการถอน กรุณาลองถอนอีกครั้งจากรายการ<br>→ **เพิกถอนคำเชิญของ {name} แล้ว แต่ GitHub ยังไม่ยืนยันการถอน กรุณาถอนคำเชิญอีกครั้งจากรายการ** |
| `invite.createdBody` | {name} can join after GitHub confirms all requested repository access.<br>→ **{name} may join after GitHub confirms all requested repository access.** | {name} จะเข้าร่วมได้หลังจาก GitHub ยืนยันสิทธิ์ repository ที่ขอทั้งหมด<br>→ **{name} จะสามารถเข้าร่วมได้หลังจาก GitHub ยืนยันสิทธิ์เข้าถึง repository ที่ขอครบถ้วนแล้ว** |
| `invite.someFailed` | GitHub could not grant some of the requested access. Personal repositories only support write invitations. Review the failed repositories before sending a new invitation.<br>→ **GitHub could not grant some of the requested access. Personal repositories support only write invitations. Please review the failed repositories before sending a new invitation.** | GitHub ให้สิทธิ์ที่ขอบางส่วนไม่ได้ repository ส่วนตัวรองรับเฉพาะคำเชิญสิทธิ์เขียน ตรวจสอบ repository ที่ไม่สำเร็จก่อนส่งคำเชิญใหม่<br>→ **GitHub ไม่สามารถให้สิทธิ์ที่ขอบางรายการได้ โดย repository ส่วนบุคคลรองรับเฉพาะคำเชิญสิทธิ์เขียน กรุณาตรวจสอบ repository ที่ไม่สำเร็จก่อนส่งคำเชิญใหม่** |
| `invite.refresh` | Refresh invitation<br>_(คงเดิม)_ | รีเฟรชคำเชิญ<br>→ **โหลดข้อมูลคำเชิญใหม่** |
| `invite.refreshing` | Refreshing…<br>_(คงเดิม)_ | กำลังรีเฟรช…<br>→ **กำลังโหลดข้อมูลใหม่…** |
| `invite.access` | Repository access on GitHub<br>_(คงเดิม)_ | สิทธิ์ repository บน GitHub<br>→ **สิทธิ์เข้าถึง repository บน GitHub** |
| `invite.connectFirst` | Connect a repository before inviting members.<br>→ **Please connect a repository before inviting members.** | เชื่อมต่อ repository ก่อนเชิญสมาชิก<br>→ **กรุณาเชื่อมต่อ repository ก่อนเชิญสมาชิก** |
| `invite.none` | No access<br>_(คงเดิม)_ | ไม่มีสิทธิ์<br>→ **ไม่มีสิทธิ์เข้าถึง** |
| `invite.hint` | GitHub sends an invitation for each repository the user cannot access yet. You need admin access to those repositories.<br>→ **GitHub will send an invitation for each repository that the user cannot yet access. You must have admin access to those repositories.** | GitHub จะส่งคำเชิญสำหรับแต่ละ repository ที่ผู้ใช้ยังเข้าถึงไม่ได้ คุณต้องมีสิทธิ์ผู้ดูแลของ repository เหล่านั้น<br>→ **GitHub จะส่งคำเชิญสำหรับแต่ละ repository ที่ผู้ใช้ยังไม่มีสิทธิ์เข้าถึง โดยคุณต้องมีสิทธิ์ผู้ดูแลของ repository เหล่านั้น** |
| `invite.inviting` | Inviting…<br>→ **Sending invitation…** | กำลังเชิญ…<br>→ **กำลังส่งคำเชิญ…** |
| `invite.error.selectAccess` | Select access to at least one repository<br>→ **Please select access to at least one repository** | เลือกสิทธิ์ของ repository อย่างน้อยหนึ่งรายการ<br>→ **กรุณาเลือกสิทธิ์เข้าถึง repository อย่างน้อยหนึ่งรายการ** |
| `invite.error.tooMany` | Select up to {max} repositories for one invitation<br>→ **You may select up to {max} repositories per invitation** | เลือก repository ได้ไม่เกิน {max} รายการต่อหนึ่งคำเชิญ<br>→ **สามารถเลือก repository ได้ไม่เกิน {max} รายการต่อหนึ่งคำเชิญ** |
| `ghm.title` | Use GitHub for membership<br>→ **Manage membership with GitHub** | ใช้ GitHub จัดการสมาชิก<br>→ **จัดการสมาชิกผ่าน GitHub** |
| `ghm.intro` | Members and roles will follow the collaborators of the connected GitHub repositories. Manual invitations and role changes stop working for this workspace.<br>→ **Members and roles will be determined by the collaborators of the connected GitHub repositories. Manual invitations and role changes will no longer be available in this workspace.** | สมาชิกและบทบาทจะเป็นไปตาม collaborator ของ GitHub repository ที่เชื่อมต่อ การเชิญและเปลี่ยนบทบาทด้วยตนเองจะใช้ไม่ได้อีกในพื้นที่ทำงานนี้<br>→ **สมาชิกและบทบาทจะกำหนดตามผู้ร่วมงานของ GitHub repository ที่เชื่อมต่อ และจะไม่สามารถเชิญสมาชิกหรือเปลี่ยนบทบาทด้วยตนเองในพื้นที่ทำงานนี้ได้อีก** |
| `ghm.checking` | Checking who would be affected…<br>→ **Identifying affected members…** | กำลังตรวจสอบว่าใครได้รับผลกระทบ…<br>→ **กำลังตรวจสอบสมาชิกที่ได้รับผลกระทบ…** |
| `ghm.noChange` | No member is added, removed or changes role.<br>→ **No members will be added or removed, and no roles will change.** | ไม่มีสมาชิกที่ถูกเพิ่ม ลบ หรือเปลี่ยนบทบาท<br>→ **ไม่มีการเพิ่มสมาชิก นำสมาชิกออก หรือเปลี่ยนบทบาท** |
| `ghm.pending.one` | {count} open invitation will be revoked here. Invitations already sent on GitHub are not withdrawn.<br>→ **{count} open invitation will be revoked in Refline. Invitations already sent on GitHub will not be withdrawn.** | คำเชิญที่ยังเปิดอยู่ {count} รายการจะถูกเพิกถอนที่นี่ ส่วนคำเชิญที่ส่งบน GitHub ไปแล้วจะไม่ถูกถอน<br>→ **คำเชิญที่ยังเปิดอยู่ {count} รายการจะถูกเพิกถอนใน Refline ส่วนคำเชิญที่ส่งบน GitHub แล้วจะไม่ถูกถอน** |
| `ghm.pending.many` | {count} open invitations will be revoked here. Invitations already sent on GitHub are not withdrawn.<br>→ **{count} open invitations will be revoked in Refline. Invitations already sent on GitHub will not be withdrawn.** | คำเชิญที่ยังเปิดอยู่ {count} รายการจะถูกเพิกถอนที่นี่ ส่วนคำเชิญที่ส่งบน GitHub ไปแล้วจะไม่ถูกถอน<br>→ **คำเชิญที่ยังเปิดอยู่ {count} รายการจะถูกเพิกถอนใน Refline ส่วนคำเชิญที่ส่งบน GitHub แล้วจะไม่ถูกถอน** |
| `ghm.sent` | {count} of them may already be live on GitHub. Review and cancel them in each repository's access settings on GitHub.<br>→ **{count} of them may already be active on GitHub. Please review and cancel them in the access settings of each repository on GitHub.** | ในจำนวนนี้ {count} รายการอาจมีผลบน GitHub แล้ว ตรวจสอบและยกเลิกได้ที่การตั้งค่าสิทธิ์ของแต่ละ repository บน GitHub<br>→ **ในจำนวนนี้ {count} รายการอาจมีผลบน GitHub แล้ว กรุณาตรวจสอบและยกเลิกที่การตั้งค่าสิทธิ์ของแต่ละ repository บน GitHub** |
| `ghm.removed.label` | Members who lose access<br>→ **Members who will lose access** | สมาชิกที่เสียสิทธิ์<br>→ **สมาชิกที่จะสูญเสียสิทธิ์เข้าถึง** |
| `ghm.removed.title` | Lose access ({count})<br>→ **Will lose access ({count})** | เสียสิทธิ์ ({count})<br>→ **จะสูญเสียสิทธิ์เข้าถึง ({count})** |
| `ghm.added.label` | Collaborators who join<br>→ **Collaborators who will be added** | Collaborator ที่จะเข้าร่วม<br>→ **ผู้ร่วมงานที่จะได้รับการเพิ่ม** |
| `ghm.added.title` | Will be added or reinstated ({count})<br>_(คงเดิม)_ | จะถูกเพิ่มหรือคืนสิทธิ์ ({count})<br>→ **จะได้รับการเพิ่มหรือคืนสิทธิ์ ({count})** |
| `ghm.changed.label` | Members whose role changes<br>→ **Members whose role will change** | สมาชิกที่บทบาทเปลี่ยน<br>→ **สมาชิกที่จะมีการเปลี่ยนบทบาท** |
| `ghm.changed.title` | Role changes ({count})<br>→ **Role will change ({count})** | เปลี่ยนบทบาท ({count})<br>→ **จะเปลี่ยนบทบาท ({count})** |
| `ghm.enabled` | GitHub now manages the members<br>→ **Membership is now managed by GitHub** | GitHub จัดการสมาชิกให้แล้ว<br>→ **เปิดใช้การจัดการสมาชิกผ่าน GitHub แล้ว** |

### งานและบอร์ด (เปลี่ยน 61 จาก 115)

| Key | English | ไทย |
| --- | --- | --- |
| `status.todo` | To do<br>_(คงเดิม)_ | ต้องทำ<br>→ **รอดำเนินการ** |
| `status.in_progress` | In progress<br>_(คงเดิม)_ | กำลังทำ<br>→ **กำลังดำเนินการ** |
| `mergeState.label` | CI after merge<br>→ **CI status after merge** | CI หลัง merge<br>→ **สถานะ CI หลัง merge** |
| `mergeState.waiting` | Waiting for CI<br>→ **Awaiting CI** | รอ CI<br>→ **รอผล CI** |
| `mergeState.unavailable` | CI result unavailable<br>_(คงเดิม)_ | อ่านผล CI ไม่ได้<br>→ **ไม่สามารถอ่านผล CI ได้** |
| `mergeState.moveDone` | Move to Done<br>→ **Move to Completed** | ย้ายไปเสร็จแล้ว<br>→ **ย้ายไปยังเสร็จสิ้น** |
| `mergeState.confirmTitle` | Move to Done before CI passes?<br>→ **Do you want to move this task to Completed before CI passes?** | ย้ายไปเสร็จแล้วทั้งที่ CI ยังไม่ผ่าน?<br>→ **ต้องการย้ายงานไปยังเสร็จสิ้นก่อนที่ CI จะผ่านหรือไม่** |
| `mergeState.confirmWaiting` | CI is still running for the merged code of {id}. After the move, Refline no longer follows its result.<br>→ **CI is still running for the merged code of {id}. After the move, Refline will no longer track its result.** | CI ของโค้ดที่ merge แล้วของ {id} ยังรันไม่เสร็จ หลังย้ายแล้ว Refline จะไม่ติดตามผล CI ให้อีก<br>→ **CI ของโค้ดที่ merge แล้วของ {id} ยังทำงานไม่เสร็จสิ้น หลังจากย้ายงาน Refline จะไม่ติดตามผล CI อีก** |
| `mergeState.confirmFailed` | CI failed for the merged code of {id}. Check the result before you treat this work as finished.<br>→ **CI failed for the merged code of {id}. Please review the result before marking this task as completed.** | CI ของโค้ดที่ merge แล้วของ {id} ไม่ผ่าน ตรวจผลก่อนถือว่างานนี้เสร็จแล้ว<br>→ **CI ของโค้ดที่ merge แล้วของ {id} ไม่ผ่าน กรุณาตรวจสอบผลก่อนกำหนดให้งานนี้เสร็จสิ้น** |
| `status.done` | Done<br>→ **Completed** | เสร็จแล้ว<br>→ **เสร็จสิ้น** |
| `task.createdNotice` | {id} created<br>→ **{id} has been created** | สร้าง {id} แล้ว<br>_(คงเดิม)_ |
| `task.move.none` | No active repository is available. Connect one first.<br>→ **No active repository is available. Please connect one first.** | ไม่มี repository ที่ใช้งานอยู่ เชื่อมต่อก่อน<br>→ **ไม่มี repository ที่พร้อมใช้งาน กรุณาเชื่อมต่อ repository ก่อน** |
| `task.conflict` | This task changed while you were editing. Your changes are kept. Check the form, then save again.<br>→ **This task was changed while you were editing. Your changes have been kept. Please review the form and save again.** | งานนี้เปลี่ยนไประหว่างที่คุณแก้ไข สิ่งที่คุณแก้ยังอยู่ครบ ตรวจฟอร์มแล้วบันทึกอีกครั้ง<br>→ **งานนี้มีการเปลี่ยนแปลงระหว่างที่คุณแก้ไข ระบบยังคงเก็บข้อมูลที่คุณแก้ไขไว้ กรุณาตรวจสอบแบบฟอร์มแล้วบันทึกอีกครั้ง** |
| `task.unclassified` | Unclassified<br>_(คงเดิม)_ | ยังไม่จัดประเภท<br>→ **ยังไม่ระบุประเภท** |
| `task.priority` | Priority<br>_(คงเดิม)_ | ความสำคัญ<br>→ **ลำดับความสำคัญ** |
| `task.unassigned` | Unassigned<br>_(คงเดิม)_ | ยังไม่มอบหมาย<br>→ **ยังไม่ได้มอบหมาย** |
| `task.assigneeLimit` | Choose up to 50 assignees.<br>→ **You may select up to 50 assignees.** | เลือกผู้รับผิดชอบได้ไม่เกิน 50 คน<br>→ **สามารถเลือกผู้รับผิดชอบได้ไม่เกิน 50 คน** |
| `task.dueDate` | Due date<br>_(คงเดิม)_ | กำหนดส่ง<br>→ **วันครบกำหนด** |
| `task.noActiveRepository` | No active repository available.<br>→ **No active repository is available.** | ไม่มี repository ที่ใช้งานอยู่<br>→ **ไม่มี repository ที่พร้อมใช้งาน** |
| `tasks.saved` | Task saved<br>→ **The task has been saved** | บันทึกงานแล้ว<br>_(คงเดิม)_ |
| `tasks.changedEdit` | Task changed. Review the refreshed task before editing again.<br>→ **The task has changed. Please review the updated task before editing again.** | งานมีการเปลี่ยนแปลง ตรวจสอบงานที่รีเฟรชแล้วก่อนแก้ไขอีกครั้ง<br>→ **งานมีการเปลี่ยนแปลง กรุณาตรวจสอบข้อมูลล่าสุดก่อนแก้ไขอีกครั้ง** |
| `tasks.moved` | Task moved<br>→ **The task has been moved** | ย้ายงานแล้ว<br>_(คงเดิม)_ |
| `tasks.moveConflict` | The task or a repository changed. Review the refreshed task before moving it.<br>→ **The task or a repository has changed. Please review the updated task before moving it.** | งานหรือ repository มีการเปลี่ยนแปลง ตรวจสอบงานที่รีเฟรชแล้วก่อนย้าย<br>→ **งานหรือ repository มีการเปลี่ยนแปลง กรุณาตรวจสอบข้อมูลล่าสุดก่อนย้าย** |
| `tasks.archived` | Task archived<br>→ **The task has been archived** | เก็บงานเข้าคลังแล้ว<br>→ **จัดเก็บงานเข้าคลังแล้ว** |
| `tasks.changedArchive` | Task changed. Review the refreshed task before archiving.<br>→ **The task has changed. Please review the updated task before archiving it.** | งานมีการเปลี่ยนแปลง ตรวจสอบงานที่รีเฟรชแล้วก่อนเก็บเข้าคลัง<br>→ **งานมีการเปลี่ยนแปลง กรุณาตรวจสอบข้อมูลล่าสุดก่อนจัดเก็บเข้าคลัง** |
| `tasks.noDueDate` | No due date<br>_(คงเดิม)_ | ไม่มีกำหนดส่ง<br>→ **ไม่ได้ระบุวันครบกำหนด** |
| `tasks.moreBranches.one` | 1 more branch<br>_(คงเดิม)_ | อีก 1 branch<br>→ **branch อีก 1 รายการ** |
| `tasks.moreBranches.many` | {count} more branches<br>_(คงเดิม)_ | อีก {count} branch<br>→ **branch อีก {count} รายการ** |
| `tasks.readOnly` | This task is read-only.<br>_(คงเดิม)_ | งานนี้อ่านได้อย่างเดียว<br>→ **งานนี้เปิดให้อ่านได้เท่านั้น** |
| `tasks.readOnlyMove` | Move it to an active repository to continue working on it.<br>→ **Please move it to an active repository to continue.** | ย้ายไปยัง repository ที่ใช้งานอยู่เพื่อทำงานต่อ<br>→ **กรุณาย้ายไปยัง repository ที่พร้อมใช้งานเพื่อดำเนินการต่อ** |
| `tasks.moveAnother` | Move to another repository<br>_(คงเดิม)_ | ย้ายไป repository อื่น<br>→ **ย้ายไปยัง repository อื่น** |
| `tasks.archive` | Archive<br>_(คงเดิม)_ | เก็บเข้าคลัง<br>→ **จัดเก็บเข้าคลัง** |
| `tasks.archivedOn` | Archived {date}<br>_(คงเดิม)_ | เก็บเมื่อ {date}<br>→ **จัดเก็บเมื่อ {date}** |
| `tasks.restored` | {id} restored to {status}<br>→ **{id} has been restored to {status}** | กู้คืน {id} แล้ว อยู่ที่ {status}<br>→ **กู้คืน {id} แล้ว สถานะปัจจุบัน: {status}** |
| `tasks.changedRestore` | Task changed. Review the refreshed list before restoring.<br>→ **The task has changed. Please review the updated list before restoring it.** | งานมีการเปลี่ยนแปลง ตรวจสอบรายการที่รีเฟรชแล้วก่อนกู้คืน<br>→ **งานมีการเปลี่ยนแปลง กรุณาตรวจสอบรายการล่าสุดก่อนกู้คืน** |
| `tasks.archivedNote` | This task is archived and read-only.<br>_(คงเดิม)_ | งานนี้อยู่ในคลังและอ่านได้อย่างเดียว<br>→ **งานนี้อยู่ในคลังและเปิดให้อ่านได้เท่านั้น** |
| `tasks.archivedInactive` | Reconnect its repository to restore it.<br>→ **Please reconnect its repository to restore the task.** | เชื่อมต่อ repository ของงานนี้อีกครั้งเพื่อกู้คืน<br>→ **กรุณาเชื่อมต่อ repository ของงานนี้อีกครั้งเพื่อกู้คืนงาน** |
| `tasks.fullView` | Open full view<br>_(คงเดิม)_ | เปิดมุมมองเต็ม<br>→ **เปิดมุมมองเต็มหน้า** |
| `tasks.noDescription` | No description<br>→ **No description provided** | ไม่มีรายละเอียด<br>→ **ไม่ได้ระบุรายละเอียด** |
| `tasks.gitBranch` | Git Branch<br>→ **Git branch** | Git Branch<br>→ **Git branch** |
| `tasks.backMine` | Back to my tasks<br>→ **Return to my tasks** | กลับไปงานของฉัน<br>→ **กลับไปยังงานของฉัน** |
| `tasks.backBoard` | Back to board<br>→ **Return to board** | กลับไปบอร์ด<br>→ **กลับไปยังบอร์ด** |
| `tasks.selectRepoHint` | Select an active repository from the sidebar to create a task.<br>→ **Please select an active repository from the sidebar to create a task.** | เลือก repository ที่ใช้งานอยู่จากแถบด้านข้างเพื่อสร้างงาน<br>→ **กรุณาเลือก repository ที่พร้อมใช้งานจากแถบด้านข้างเพื่อสร้างงาน** |
| `sort.priority` | Priority<br>_(คงเดิม)_ | ความสำคัญ<br>→ **ลำดับความสำคัญ** |
| `sort.due_date` | Due date<br>_(คงเดิม)_ | กำหนดส่ง<br>→ **วันครบกำหนด** |
| `tasks.allPriorities` | All priorities<br>_(คงเดิม)_ | ทุกระดับความสำคัญ<br>→ **ทุกลำดับความสำคัญ** |
| `tasks.allAssignees` | All assignees<br>_(คงเดิม)_ | ทุกคน<br>→ **ผู้รับผิดชอบทั้งหมด** |
| `tasks.unknownMember` | Unknown member<br>_(คงเดิม)_ | ไม่พบชื่อสมาชิก<br>→ **ไม่ทราบชื่อสมาชิก** |
| `tasks.loadMoreRepositories` | Load more repositories<br>_(คงเดิม)_ | โหลด repository เพิ่ม<br>→ **โหลด repository เพิ่มเติม** |
| `tasks.loadMoreMembers` | Load more members<br>_(คงเดิม)_ | โหลดสมาชิกเพิ่ม<br>→ **โหลดสมาชิกเพิ่มเติม** |
| `tasks.incomplete` | Some repositories could not be checked on GitHub, so their tasks are not shown. If this keeps happening, limit the GitHub App installation to selected repositories.<br>→ **Some repositories could not be verified on GitHub, so their tasks are not shown. If the problem persists, please limit the GitHub App installation to selected repositories.** | ตรวจสอบบาง repository บน GitHub ไม่ได้ จึงไม่แสดงงานของ repository เหล่านั้น หากเกิดซ้ำ ให้จำกัดการติดตั้ง GitHub App ไว้เฉพาะ repository ที่เลือก<br>→ **ไม่สามารถตรวจสอบ repository บางรายการบน GitHub ได้ จึงไม่แสดงงานของ repository ดังกล่าว หากยังพบปัญหา กรุณาจำกัดการติดตั้ง GitHub App เฉพาะ repository ที่เลือก** |
| `tasks.tryAgain` | Try again<br>_(คงเดิม)_ | ลองอีกครั้ง<br>→ **ลองใหม่อีกครั้ง** |
| `tasks.none.mine` | Tasks assigned to you will appear here.<br>_(คงเดิม)_ | งานที่มอบหมายให้คุณจะแสดงที่นี่<br>→ **งานที่มอบหมายให้คุณจะปรากฏที่นี่** |
| `tasks.none.board` | Create a task or adjust your filters.<br>→ **Please create a task or adjust the filters.** | สร้างงานหรือปรับตัวกรอง<br>→ **กรุณาสร้างงานหรือปรับตัวกรอง** |
| `tasks.none.archived` | No archived tasks match. Archived tasks appear here.<br>→ **No matching archived tasks. Archived tasks will appear here.** | ไม่พบงานในคลัง งานที่เก็บเข้าคลังจะแสดงที่นี่<br>→ **ไม่พบงานในคลังที่ตรงกับเงื่อนไข งานที่จัดเก็บเข้าคลังจะปรากฏที่นี่** |
| `tasks.group.overdue` | Overdue<br>_(คงเดิม)_ | เลยกำหนด<br>→ **เกินกำหนด** |
| `tasks.group.upcoming` | Upcoming<br>_(คงเดิม)_ | กำลังจะถึง<br>→ **ยังไม่ถึงกำหนด** |
| `tasks.group.unscheduled` | No due date<br>_(คงเดิม)_ | ไม่มีกำหนดส่ง<br>→ **ไม่ได้ระบุวันครบกำหนด** |
| `tasks.group.completed` | Completed<br>_(คงเดิม)_ | เสร็จสมบูรณ์<br>→ **เสร็จสิ้น** |
| `tasks.archive.title` | Archive task<br>_(คงเดิม)_ | เก็บงานเข้าคลัง<br>→ **จัดเก็บงานเข้าคลัง** |
| `tasks.archive.message` | Archive {id}? Its history will be retained.<br>→ **Do you want to archive {id}? Its history will be retained.** | เก็บ {id} เข้าคลัง? ประวัติจะยังอยู่<br>→ **ต้องการจัดเก็บ {id} เข้าคลังหรือไม่ ระบบจะยังคงเก็บประวัติไว้** |

### ภาพรวมและกิจกรรม (เปลี่ยน 53 จาก 85)

| Key | English | ไทย |
| --- | --- | --- |
| `overview.incomplete` | Some repositories could not be checked on GitHub, so their tasks are not counted.<br>→ **Some repositories could not be verified on GitHub, so their tasks are not included in the count.** | ตรวจสอบบาง repository บน GitHub ไม่ได้ จึงไม่นับงานของ repository เหล่านั้น<br>→ **ไม่สามารถตรวจสอบ repository บางรายการบน GitHub ได้ จึงไม่นับรวมงานของ repository ดังกล่าว** |
| `overview.noActivity` | No activity yet.<br>→ **No activity has been recorded.** | ยังไม่มีกิจกรรม<br>→ **ยังไม่มีกิจกรรมที่บันทึกไว้** |
| `overview.statuses` | Tasks by status<br>_(คงเดิม)_ | งานแยกตามสถานะ<br>→ **งานจำแนกตามสถานะ** |
| `overview.open.one` | {count} open branch<br>_(คงเดิม)_ | เปิดอยู่ {count} branch<br>→ **branch ที่เปิดอยู่ {count} รายการ** |
| `overview.open.many` | {count} open branches<br>_(คงเดิม)_ | เปิดอยู่ {count} branch<br>→ **branch ที่เปิดอยู่ {count} รายการ** |
| `overview.attention.one` | {count} task needs attention<br>→ **{count} task requires attention** | ต้องดูแล {count} งาน<br>→ **งานที่ต้องติดตาม {count} รายการ** |
| `overview.attention.many` | {count} tasks need attention<br>→ **{count} tasks require attention** | ต้องดูแล {count} งาน<br>→ **งานที่ต้องติดตาม {count} รายการ** |
| `map.title` | Branch map<br>_(คงเดิม)_ | แผนที่ branch<br>→ **แผนผัง branch** |
| `map.recent` | Last 14 days<br>_(คงเดิม)_ | 14 วันล่าสุด<br>→ **ย้อนหลัง 14 วัน** |
| `map.base` | Base: {base}<br>_(คงเดิม)_ | ฐาน: {base}<br>→ **Base: {base}** |
| `map.empty` | No branches to show. Open a task on the board to create one.<br>→ **There are no branches to display. Open a task on the board to create one.** | ยังไม่มี branch ให้แสดง เปิดงานบนบอร์ดเพื่อสร้าง branch<br>→ **ไม่มี branch ที่จะแสดง กรุณาเปิดงานบนบอร์ดเพื่อสร้าง branch** |
| `map.emptyLoaded` | No branches to show from the loaded data. Open the board<br>→ **There are no branches to display in the loaded data. Open the board.** | ไม่พบ branch ในข้อมูลที่โหลด เปิดบอร์ด<br>→ **ไม่มี branch ที่จะแสดงในข้อมูลที่โหลดแล้ว เปิดบอร์ด** |
| `map.more` | Showing the newest 12. See all branches<br>→ **Showing the 12 most recent branches. View all branches.** | แสดง 12 รายการล่าสุด ดู branch ทั้งหมด<br>→ **แสดง branch ล่าสุด 12 รายการ ดู branch ทั้งหมด** |
| `map.incomplete` | Older branches are not shown.<br>_(คงเดิม)_ | ไม่ได้แสดง branch ที่เก่ากว่านี้<br>→ **ไม่แสดง branch ที่เก่ากว่านี้** |
| `map.repositoriesIncomplete` | Some repositories are missing from the map.<br>→ **Some repositories are not included in the map.** | แผนที่ยังแสดงข้อมูล repository ไม่ครบ<br>→ **แผนผังนี้ไม่รวม repository บางรายการ** |
| `map.mergedAt` | Merged {date}.<br>_(คงเดิม)_ | Merge เมื่อ {date}<br>→ **merge เมื่อ {date}** |
| `attention.title` | Needs attention<br>→ **Requires attention** | ต้องดูแล<br>→ **งานที่ต้องติดตาม** |
| `attention.overdue.one` | {count} day overdue<br>→ **Overdue by {count} day** | เลยกำหนด {count} วัน<br>→ **เกินกำหนด {count} วัน** |
| `attention.overdue.many` | {count} days overdue<br>→ **Overdue by {count} days** | เลยกำหนด {count} วัน<br>→ **เกินกำหนด {count} วัน** |
| `attention.none` | Nothing needs attention.<br>→ **No tasks require attention.** | ไม่มีงานที่ต้องดูแล<br>→ **ไม่มีงานที่ต้องติดตาม** |
| `attention.noneLoaded` | Nothing in the loaded tasks needs attention.<br>→ **None of the loaded tasks require attention.** | ไม่มีงานที่ต้องดูแลในรายการที่โหลดแล้ว<br>→ **ไม่มีงานที่ต้องติดตามในรายการที่โหลดแล้ว** |
| `attention.more` | {count} more on the board<br>_(คงเดิม)_ | อีก {count} งานบนบอร์ด<br>→ **งานอีก {count} รายการบนบอร์ด** |
| `activity.emptyTitle` | No activity to show<br>→ **No activity to display** | ไม่มีกิจกรรมที่จะแสดง<br>_(คงเดิม)_ |
| `activity.emptyBody` | Changes to tasks, repositories, branches and members appear here.<br>→ **Changes to tasks, repositories, branches and members will appear here.** | การเปลี่ยนแปลงของงาน repository branch และสมาชิกจะแสดงที่นี่<br>→ **การเปลี่ยนแปลงของงาน repository branch และสมาชิกจะปรากฏที่นี่** |
| `activity.someMember` | A workspace member<br>_(คงเดิม)_ | สมาชิกพื้นที่ทำงาน<br>→ **สมาชิกของพื้นที่ทำงาน** |
| `activity.fromTo` | {from} to {to}<br>_(คงเดิม)_ | {from} เป็น {to}<br>→ **จาก {from} เป็น {to}** |
| `outcome.failure` | Failed<br>_(คงเดิม)_ | ล้มเหลว<br>→ **ไม่สำเร็จ** |
| `outcome.pending` | Pending<br>_(คงเดิม)_ | รอดำเนินการ<br>→ **รอผลยืนยัน** |
| `action.task.updated` | updated a task<br>_(คงเดิม)_ | อัปเดตงาน<br>→ **แก้ไขงาน** |
| `action.task.archived` | archived a task<br>_(คงเดิม)_ | เก็บงานเข้าคลัง<br>→ **จัดเก็บงานเข้าคลัง** |
| `action.task.started` | moved a task to In progress after the first commit<br>_(คงเดิม)_ | ย้ายงานไปกำลังทำหลังมี commit แรก<br>→ **ย้ายงานไปยังกำลังดำเนินการหลังมี commit แรก** |
| `action.task.merged` | moved a task to Merged<br>_(คงเดิม)_ | ย้ายงานไป Merge แล้ว<br>→ **ย้ายงานไปยัง Merge แล้ว** |
| `action.task.completed` | moved a task to Done after CI passed<br>→ **moved a task to Completed after CI passed** | ย้ายงานไปเสร็จแล้วหลัง CI ผ่าน<br>→ **ย้ายงานไปยังเสร็จสิ้นหลัง CI ผ่าน** |
| `action.label.updated` | updated a label<br>_(คงเดิม)_ | อัปเดตป้ายกำกับ<br>→ **แก้ไขป้ายกำกับ** |
| `action.label.deleted` | removed a label<br>→ **deleted a label** | ลบป้ายกำกับ<br>_(คงเดิม)_ |
| `action.repository.unavailable` | reported a repository as unavailable<br>_(คงเดิม)_ | รายงานว่า repository ใช้งานไม่ได้<br>→ **รายงานว่า repository ไม่พร้อมใช้งาน** |
| `action.repository.available` | made a repository available again<br>→ **restored the availability of a repository** | ทำให้ repository กลับมาใช้งานได้<br>→ **ทำให้ repository กลับมาพร้อมใช้งาน** |
| `action.member.role_changed` | changed a member role<br>→ **changed the role of a member** | เปลี่ยนบทบาทสมาชิก<br>→ **เปลี่ยนบทบาทของสมาชิก** |
| `action.member.removed` | removed a member<br>_(คงเดิม)_ | ลบสมาชิก<br>→ **นำสมาชิกออก** |
| `action.invitation.repository_access` | updated repository access<br>_(คงเดิม)_ | อัปเดตสิทธิ์ repository<br>→ **แก้ไขสิทธิ์เข้าถึง repository** |
| `action.branch.pending` | requested branch creation<br>→ **requested the creation of a branch** | ขอสร้าง branch<br>→ **ส่งคำขอสร้าง branch** |
| `action.branch.failed` | could not create a branch<br>→ **was unable to create a branch** | สร้าง branch ไม่สำเร็จ<br>_(คงเดิม)_ |
| `action.branch.conflict` | encountered a branch conflict<br>→ **encountered an existing branch with the same name** | พบ branch ที่ชื่อซ้ำ<br>→ **พบ branch ที่มีชื่อซ้ำกัน** |
| `action.branch.unknown` | has an unconfirmed branch creation<br>→ **requested a branch whose creation is unconfirmed** | มีการสร้าง branch ที่ยังไม่ยืนยันผล<br>→ **ส่งคำขอสร้าง branch ที่ยังไม่ได้รับการยืนยันผล** |
| `action.branch.merge_failed` | could not merge a branch<br>→ **was unable to merge a branch** | merge branch ไม่สำเร็จ<br>_(คงเดิม)_ |
| `action.branch.deleted_unmerged` | deleted a branch that was not merged<br>→ **deleted an unmerged branch** | ลบ branch ที่ยังไม่ได้ merge<br>_(คงเดิม)_ |
| `action.branch.delete_failed` | could not delete a branch<br>→ **was unable to delete a branch** | ลบ branch ไม่สำเร็จ<br>_(คงเดิม)_ |
| `action.branch.restored` | restored a deleted branch<br>_(คงเดิม)_ | กู้คืน branch ที่ลบแล้ว<br>→ **กู้คืน branch ที่ถูกลบ** |
| `action.branch.restore_failed` | could not restore a branch<br>→ **was unable to restore a branch** | กู้คืน branch ไม่สำเร็จ<br>_(คงเดิม)_ |
| `action.notification.saved` | changed chat notifications<br>→ **updated the chat notification settings** | เปลี่ยนการแจ้งเตือนในแชต<br>→ **เปลี่ยนการตั้งค่าการแจ้งเตือนผ่านแชต** |
| `action.notification.removed` | removed chat notifications<br>→ **removed the chat notification settings** | ลบการแจ้งเตือนในแชต<br>→ **ลบการตั้งค่าการแจ้งเตือนผ่านแชต** |
| `action.workspace.updated` | changed the workspace settings<br>→ **updated the workspace settings** | เปลี่ยนการตั้งค่าพื้นที่ทำงาน<br>→ **เปลี่ยนการตั้งค่าของพื้นที่ทำงาน** |
| `action.workspace.github_management_enabled` | switched membership to GitHub<br>→ **enabled membership management through GitHub** | เปลี่ยนไปจัดการสมาชิกผ่าน GitHub<br>→ **เปิดใช้การจัดการสมาชิกผ่าน GitHub** |

### Repository (เปลี่ยน 12 จาก 28)

| Key | English | ไทย |
| --- | --- | --- |
| `repo.state.unavailable` | Unavailable on GitHub<br>_(คงเดิม)_ | ใช้งานบน GitHub ไม่ได้<br>→ **ไม่พร้อมใช้งานบน GitHub** |
| `repo.empty.title` | No repositories to show<br>→ **No repositories to display** | ไม่มี repository ที่จะแสดง<br>_(คงเดิม)_ |
| `repo.empty.manager` | Reconnect the repository associated with this workspace.<br>→ **Please reconnect the repository associated with this workspace.** | เชื่อมต่อ repository ที่เกี่ยวข้องกับพื้นที่ทำงานนี้อีกครั้ง<br>→ **กรุณาเชื่อมต่อ repository ของพื้นที่ทำงานนี้อีกครั้ง** |
| `repo.empty.viewer` | You can see connected repositories that your GitHub account can access.<br>→ **Connected repositories that your GitHub account can access will appear here.** | คุณจะเห็น repository ที่เชื่อมต่อและบัญชี GitHub ของคุณเข้าถึงได้<br>→ **repository ที่เชื่อมต่อและบัญชี GitHub ของคุณมีสิทธิ์เข้าถึงจะปรากฏที่นี่** |
| `repo.noMatch` | No loaded repository matches.<br>→ **No matching repositories among those loaded.** | ไม่พบ repository ที่ตรงกัน<br>→ **ไม่พบ repository ที่ตรงกับเงื่อนไขในรายการที่โหลดแล้ว** |
| `repo.disconnect.message` | {name} can no longer be used in this workspace. History stays, and nothing changes on GitHub.<br>→ **{name} will no longer be available in this workspace. Its history will be retained, and no changes will be made on GitHub.** | ใช้ {name} ในพื้นที่ทำงานนี้ไม่ได้อีก ประวัติจะยังอยู่ และไม่มีอะไรเปลี่ยนบน GitHub<br>→ **{name} จะไม่สามารถใช้งานในพื้นที่ทำงานนี้ได้อีก ระบบจะยังคงเก็บประวัติไว้ และไม่มีการเปลี่ยนแปลงบน GitHub** |
| `repo.connected` | {name} connected<br>→ **{name} has been connected** | เชื่อมต่อ {name} แล้ว<br>_(คงเดิม)_ |
| `repo.disconnected` | {name} disconnected<br>→ **{name} has been disconnected** | ยกเลิกการเชื่อมต่อ {name} แล้ว<br>_(คงเดิม)_ |
| `repo.connect.intro` | Repositories already associated with this workspace can be reconnected when the Refline GitHub App is installed.<br>→ **Repositories already associated with this workspace can be reconnected once the Refline GitHub App is installed.** | repository ที่เคยเชื่อมกับพื้นที่ทำงานนี้เชื่อมต่อใหม่ได้เมื่อติดตั้ง Refline GitHub App แล้ว<br>→ **repository ที่เคยเชื่อมต่อกับพื้นที่ทำงานนี้สามารถเชื่อมต่ออีกครั้งได้เมื่อติดตั้ง Refline GitHub App แล้ว** |
| `repo.connect.none` | No repositories are available. Install the GitHub App or choose more repositories, then refresh.<br>→ **No repositories are available. Please install the GitHub App or select additional repositories, then refresh.** | ไม่มี repository ที่ใช้ได้ ติดตั้ง GitHub App หรือเลือก repository เพิ่ม แล้วรีเฟรช<br>→ **ไม่มี repository ที่พร้อมใช้งาน กรุณาติดตั้ง GitHub App หรือเลือก repository เพิ่มเติม แล้วโหลดข้อมูลใหม่** |
| `repo.unavailable` | Repository unavailable<br>_(คงเดิม)_ | Repository ใช้งานไม่ได้<br>→ **repository ไม่พร้อมใช้งาน** |
| `repo.disconnectedName` | Repository disconnected<br>_(คงเดิม)_ | Repository ถูกยกเลิกการเชื่อมต่อ<br>→ **repository ที่ยกเลิกการเชื่อมต่อแล้ว** |

### Branch (เปลี่ยน 63 จาก 126)

| Key | English | ไทย |
| --- | --- | --- |
| `branches.connectHint` | Connect a GitHub repository to see its branches.<br>→ **Connect a GitHub repository to view its branches.** | เชื่อมต่อ GitHub repository เพื่อดู branch<br>→ **กรุณาเชื่อมต่อ GitHub repository เพื่อดู branch** |
| `branches.copied` | Copied {name}<br>→ **{name} has been copied** | คัดลอก {name} แล้ว<br>_(คงเดิม)_ |
| `branches.copyManual` | Select and copy the branch name manually.<br>→ **Please select and copy the branch name manually.** | เลือกและคัดลอกชื่อ branch ด้วยตนเอง<br>→ **กรุณาเลือกและคัดลอกชื่อ branch ด้วยตนเอง** |
| `branches.tryOther` | Try another search.<br>→ **Please try a different search term.** | ลองค้นหาด้วยคำอื่น<br>→ **กรุณาค้นหาด้วยคำอื่น** |
| `branches.noneYet` | This repository has no branches yet.<br>→ **This repository has no branches.** | repository นี้ยังไม่มี branch<br>→ **repository นี้ไม่มี branch** |
| `branches.protected` | Protected<br>_(คงเดิม)_ | Protected<br>→ **ได้รับการป้องกัน** |
| `branches.authorTitle` | Author of the latest commit<br>_(คงเดิม)_ | ผู้เขียน commit ล่าสุด<br>→ **ผู้จัดทำ commit ล่าสุด** |
| `branches.unknownAuthor` | Unknown author<br>_(คงเดิม)_ | ไม่ทราบผู้เขียน<br>→ **ไม่ทราบผู้จัดทำ** |
| `branches.group.check` | Needs a check<br>→ **Requires verification** | ต้องตรวจสอบ<br>_(คงเดิม)_ |
| `branches.refline.none` | No branches have been created from Refline yet. Open a task to create one.<br>→ **No branches have been created from Refline. Open a task to create one.** | ยังไม่มี branch ที่สร้างจาก Refline เปิดงานเพื่อสร้าง branch ได้<br>→ **ยังไม่มี branch ที่สร้างจาก Refline กรุณาเปิดงานเพื่อสร้าง branch** |
| `branchState.commits` | Has commits<br>→ **In development** | มี commit แล้ว<br>→ **กำลังพัฒนา** |
| `branchState.waiting` | CI running<br>_(คงเดิม)_ | CI กำลังทำงาน<br>→ **กำลังตรวจสอบ CI** |
| `branchState.taskWaiting` | Task CI running<br>_(คงเดิม)_ | CI ของงานกำลังทำงาน<br>→ **กำลังตรวจสอบ CI ของงาน** |
| `detail.changesFailed` | The changes could not be read from GitHub.<br>→ **Unable to retrieve the changes from GitHub.** | อ่านการเปลี่ยนแปลงจาก GitHub ไม่สำเร็จ<br>→ **ไม่สามารถอ่านการเปลี่ยนแปลงจาก GitHub ได้** |
| `steps.base` | Branched from {base}<br>→ **Created from {base}** | แตกจาก {base}<br>→ **สร้างจาก {base}** |
| `steps.nextPull` | Opens a pull request first<br>→ **A pull request must be opened first** | เปิด pull request ก่อน<br>→ **ต้องเปิด pull request ก่อน** |
| `branchStatus.pending` | Pending<br>_(คงเดิม)_ | รอดำเนินการ<br>→ **รอผลการสร้าง** |
| `branchStatus.failed` | Failed<br>_(คงเดิม)_ | ล้มเหลว<br>→ **ไม่สำเร็จ** |
| `branchStatus.conflict` | Conflict<br>→ **Name conflict** | ขัดแย้ง<br>→ **ชื่อซ้ำ** |
| `branchOp.checkFailed` | Could not check branch status<br>→ **Unable to check the branch status** | ตรวจสอบสถานะ branch ไม่ได้<br>→ **ไม่สามารถตรวจสอบสถานะ branch ได้** |
| `branchOp.switchCopied` | Switch command copied<br>→ **The switch command has been copied** | คัดลอกคำสั่ง switch แล้ว<br>_(คงเดิม)_ |
| `branchOp.copyManual` | Select and copy the command manually.<br>→ **Please select and copy the command manually.** | เลือกและคัดลอกคำสั่งด้วยตนเอง<br>→ **กรุณาเลือกและคัดลอกคำสั่งด้วยตนเอง** |
| `branchOp.refPresent` | GitHub reports that the ref exists. This creation attempt is still unconfirmed.<br>→ **GitHub reports that the ref exists. This creation attempt remains unconfirmed.** | GitHub รายงานว่า ref มีอยู่ แต่การสร้างครั้งนี้ยังไม่ยืนยันผล<br>→ **GitHub รายงานว่ามี ref นี้อยู่ แต่การสร้างครั้งนี้ยังไม่ได้รับการยืนยันผล** |
| `branchOp.refAbsent` | The ref is currently absent. The result of this creation attempt remains unknown.<br>→ **The ref does not currently exist. The result of this creation attempt remains unknown.** | ขณะนี้ไม่พบ ref ผลของการสร้างครั้งนี้ยังไม่ทราบ<br>→ **ขณะนี้ไม่พบ ref และยังไม่ทราบผลของการสร้างครั้งนี้** |
| `branchOp.unconfirmed` | GitHub creation could not be confirmed. Check the recorded status before taking further action.<br>→ **The creation on GitHub could not be confirmed. Please check the recorded status before taking further action.** | ยืนยันการสร้างบน GitHub ไม่ได้ ตรวจสอบสถานะที่บันทึกไว้ก่อนดำเนินการต่อ<br>→ **ไม่สามารถยืนยันการสร้างบน GitHub ได้ กรุณาตรวจสอบสถานะที่บันทึกไว้ก่อนดำเนินการต่อ** |
| `branchOp.pending` | Creation is awaiting a confirmed result.<br>→ **The creation is awaiting confirmation.** | การสร้างกำลังรอผลที่ยืนยันแล้ว<br>→ **การสร้างอยู่ระหว่างรอการยืนยันผล** |
| `branchOp.conflict` | The target branch already exists. Choose another name.<br>→ **The target branch already exists. Please choose another name.** | branch ปลายทางมีอยู่แล้ว เลือกชื่ออื่น<br>→ **มี branch ปลายทางอยู่แล้ว กรุณาเลือกชื่ออื่น** |
| `branchOp.failed` | GitHub rejected the creation request.<br>_(คงเดิม)_ | GitHub ปฏิเสธคำขอสร้าง<br>→ **GitHub ปฏิเสธคำขอสร้าง branch** |
| `branchOp.runLocal` | Run in the local repository with remote origin.<br>→ **Run this command in the local repository whose remote is origin.** | รันใน repository ในเครื่องที่มี remote origin<br>→ **เรียกใช้คำสั่งนี้ใน repository บนเครื่องที่มี remote ชื่อ origin** |
| `branchOp.empty` | No branches linked<br>→ **No linked branches** | ยังไม่มี branch ที่ผูกไว้<br>→ **ไม่มี branch ที่เชื่อมโยง** |
| `branchOp.newCommits.one` | {count} new commit is not merged yet.<br>→ **{count} new commit has not been merged.** | มี commit ใหม่ {count} รายการที่ยังไม่ได้ merge<br>_(คงเดิม)_ |
| `branchOp.newCommits.many` | {count} new commits are not merged yet.<br>→ **{count} new commits have not been merged.** | มี commit ใหม่ {count} รายการที่ยังไม่ได้ merge<br>_(คงเดิม)_ |
| `deleteBranch.message` | This deletes the branch on GitHub for everyone. Its changes are already merged into {base}.<br>→ **This will delete the branch on GitHub for all users. Its changes have already been merged into {base}.** | การลบนี้มีผลบน GitHub กับทุกคน การเปลี่ยนแปลงของ branch นี้ merge เข้า {base} แล้ว<br>→ **การลบ branch บน GitHub มีผลกับผู้ใช้ทุกคน การเปลี่ยนแปลงของ branch นี้ได้รับการ merge เข้า {base} แล้ว** |
| `deleteBranch.restore` | You can usually restore it here or from the pull request on GitHub.<br>→ **The branch can usually be restored here or from the pull request on GitHub.** | โดยปกติคุณกู้คืน branch ได้จากที่นี่ หรือจากหน้า pull request บน GitHub<br>→ **โดยทั่วไปสามารถกู้คืน branch ได้จากที่นี่ หรือจากหน้า pull request บน GitHub** |
| `deleteBranch.empty` | This deletes the branch on GitHub for everyone. All its commits are already in {base}.<br>→ **This will delete the branch on GitHub for all users. All of its commits are already in {base}.** | การลบนี้มีผลบน GitHub กับทุกคน commit ทั้งหมดของ branch นี้อยู่ใน {base} แล้ว<br>→ **การลบ branch บน GitHub มีผลกับผู้ใช้ทุกคน commit ทั้งหมดของ branch นี้อยู่ใน {base} แล้ว** |
| `deleteBranch.unmerged.one` | {count} commit is not in {base}. Deleting the branch on GitHub discards it for everyone.<br>→ **{count} commit is not in {base}. Deleting the branch on GitHub will discard it for all users.** | มี {count} commit ที่ไม่อยู่ใน {base} การลบ branch บน GitHub จะทิ้ง commit นี้สำหรับทุกคน<br>→ **มี {count} commit ที่ไม่อยู่ใน {base} หากลบ branch บน GitHub ผู้ใช้ทุกคนจะสูญเสีย commit นี้** |
| `deleteBranch.unmerged.many` | {count} commits are not in {base}. Deleting the branch on GitHub discards them for everyone.<br>→ **{count} commits are not in {base}. Deleting the branch on GitHub will discard them for all users.** | มี {count} commit ที่ไม่อยู่ใน {base} การลบ branch บน GitHub จะทิ้ง commit เหล่านี้สำหรับทุกคน<br>→ **มี {count} commit ที่ไม่อยู่ใน {base} หากลบ branch บน GitHub ผู้ใช้ทุกคนจะสูญเสีย commit เหล่านี้** |
| `deleteBranch.baseMissing` | The base branch {base} no longer exists on GitHub, so the commits that would be lost cannot be counted.<br>→ **The base branch {base} no longer exists on GitHub, so the number of commits that would be lost cannot be determined.** | ไม่มี base branch {base} บน GitHub แล้ว จึงนับ commit ที่จะหายไปไม่ได้<br>→ **ไม่พบ base branch {base} บน GitHub แล้ว จึงไม่สามารถนับจำนวน commit ที่จะสูญหายได้** |
| `deleteBranch.gone` | This branch no longer exists on GitHub. Refline will record it as deleted.<br>_(คงเดิม)_ | ไม่มี branch นี้บน GitHub แล้ว Refline จะบันทึกว่าลบแล้ว<br>→ **ไม่พบ branch นี้บน GitHub แล้ว Refline จะบันทึกสถานะเป็นลบแล้ว** |
| `deleteBranch.tryRestore` | You can try to restore it here later, but GitHub can remove its commits at any time.<br>→ **You may attempt to restore it here later, but GitHub can remove its commits at any time.** | คุณลองกู้คืนจากที่นี่ภายหลังได้ แต่ GitHub อาจลบ commit ของ branch นี้เมื่อใดก็ได้<br>→ **คุณสามารถลองกู้คืนจากที่นี่ในภายหลังได้ แต่ GitHub อาจลบ commit ของ branch นี้เมื่อใดก็ได้** |
| `deleteBranch.creator` | {name} created this branch.<br>→ **This branch was created by {name}.** | {name} เป็นคนสร้าง branch นี้<br>→ **branch นี้สร้างโดย {name}** |
| `deleteBranch.confirmName` | Type the branch name to confirm<br>→ **Enter the branch name to confirm** | พิมพ์ชื่อ branch เพื่อยืนยัน<br>_(คงเดิม)_ |
| `deleteBranch.protected` | This branch is protected on GitHub, so it cannot be deleted here. If its rules allow it, delete it on GitHub.<br>→ **This branch is protected on GitHub and cannot be deleted here. If its rules permit, please delete it on GitHub.** | branch นี้ถูกป้องกันบน GitHub จึงลบจากที่นี่ไม่ได้ ถ้ากฎของ branch อนุญาต ให้ลบบน GitHub<br>→ **branch นี้ได้รับการป้องกันบน GitHub จึงไม่สามารถลบจากที่นี่ได้ หากกฎของ branch อนุญาต กรุณาลบบน GitHub** |
| `deleteBranch.deleted` | The branch was deleted on GitHub.<br>→ **The branch has been deleted on GitHub.** | ลบ branch บน GitHub แล้ว<br>_(คงเดิม)_ |
| `restoreBranch.message` | This creates the branch on GitHub again, at the commit shown below.<br>→ **This will recreate the branch on GitHub at the commit shown below.** | การกู้คืนนี้สร้าง branch บน GitHub อีกครั้ง ที่ commit ด้านล่าง<br>→ **การกู้คืนจะสร้าง branch บน GitHub อีกครั้ง ณ commit ที่แสดงด้านล่าง** |
| `restoreBranch.changed` | This branch was deleted again at another commit. Close this window and check the branch.<br>→ **This branch was deleted again at another commit. Please close this window and check the branch.** | branch นี้ถูกลบอีกครั้งที่ commit อื่น กรุณาปิดหน้าต่างนี้แล้วตรวจ branch อีกครั้ง<br>→ **branch นี้ถูกลบอีกครั้งที่ commit อื่น กรุณาปิดหน้าต่างนี้แล้วตรวจสอบ branch อีกครั้ง** |
| `restoreBranch.unavailable` | The last commit of this branch is not known, so it cannot be restored here.<br>→ **The last commit of this branch is unknown, so it cannot be restored here.** | ไม่ทราบ commit ล่าสุดของ branch นี้ จึงกู้คืนจากที่นี่ไม่ได้<br>→ **ไม่ทราบ commit ล่าสุดของ branch นี้ จึงไม่สามารถกู้คืนจากที่นี่ได้** |
| `restoreBranch.restored` | The branch was restored on GitHub.<br>→ **The branch has been restored on GitHub.** | กู้คืน branch บน GitHub แล้ว<br>_(คงเดิม)_ |
| `branchDlg.confirmFailed` | Could not confirm branch creation<br>→ **Unable to confirm the branch creation** | ยืนยันการสร้าง branch ไม่ได้<br>→ **ไม่สามารถยืนยันการสร้าง branch ได้** |
| `branchDlg.retryHint` | Retry uses the same request key to check any recorded attempt.<br>→ **Retrying uses the same request key to check any recorded attempt.** | การลองใหม่ใช้คีย์คำขอเดิมเพื่อตรวจสอบความพยายามที่บันทึกไว้<br>→ **การลองใหม่จะใช้รหัสคำขอเดิมเพื่อตรวจสอบการดำเนินการที่บันทึกไว้** |
| `branchDlg.retry` | Retry same request<br>→ **Retry the same request** | ลองคำขอเดิมอีกครั้ง<br>→ **ส่งคำขอเดิมอีกครั้ง** |
| `branchDlg.unmerged.one` | This task already has a branch that is not merged<br>→ **This task already has an unmerged branch** | task นี้มี branch ที่ยังไม่ merge อยู่แล้ว<br>→ **งานนี้มี branch ที่ยังไม่ได้ merge อยู่แล้ว** |
| `branchDlg.unmerged.many` | This task already has {count} branches that are not merged<br>→ **This task already has {count} unmerged branches** | task นี้มี {count} branch ที่ยังไม่ merge อยู่แล้ว<br>→ **งานนี้มี branch ที่ยังไม่ได้ merge อยู่แล้ว {count} รายการ** |
| `branchDlg.unmergedHint` | You can still create another one. The task moves to Merged only when none of its branches is left unmerged.<br>→ **You may still create another branch. The task will move to Merged only when it has no unmerged branches.** | ยังสร้างเพิ่มได้ แต่ task จะย้ายไป Merged เมื่อไม่มี branch ที่ยังไม่ merge เหลืออยู่<br>→ **คุณยังสามารถสร้าง branch เพิ่มได้ โดยงานจะย้ายไปยัง Merge แล้ว เมื่อไม่มี branch ที่ยังไม่ได้ merge เหลืออยู่** |
| `branchDlg.selectRepository` | Select an active repository<br>→ **Please select an active repository** | เลือก repository ที่ใช้งานอยู่<br>→ **กรุณาเลือก repository ที่พร้อมใช้งาน** |
| `branchDlg.selectBase` | Select a base branch<br>→ **Please select a base branch** | เลือก base branch<br>→ **กรุณาเลือก base branch** |
| `branchDlg.generate` | Generate<br>→ **Generate name** | สร้างชื่อ<br>_(คงเดิม)_ |
| `branchDlg.nameHelp` | Generate suggests a name from the task. You can edit it.<br>→ **"Generate name" suggests a name based on the task. You may edit it.** | “สร้างชื่อ” จะเสนอชื่อจากข้อมูลงาน และคุณแก้ไขได้<br>→ **“สร้างชื่อ” จะเสนอชื่อจากข้อมูลของงาน โดยคุณสามารถแก้ไขได้** |
| `branchDlg.nameReserved` | This name has already been used in Refline and cannot be reused, even if the branch was deleted. Choose another name.<br>→ **This name has already been used in Refline and cannot be reused, even if the branch was deleted. Please choose another name.** | ชื่อนี้เคยใช้สร้าง branch ใน Refline แล้ว ใช้ซ้ำไม่ได้แม้จะลบ branch ไปแล้ว กรุณาใช้ชื่ออื่น<br>→ **ชื่อนี้เคยใช้สร้าง branch ใน Refline แล้ว และไม่สามารถใช้ซ้ำได้แม้ branch จะถูกลบไปแล้ว กรุณาเลือกชื่ออื่น** |
| `branchDlg.nameExists` | A branch with this name already exists on GitHub. Choose another name.<br>→ **A branch with this name already exists on GitHub. Please choose another name.** | มี branch ชื่อนี้บน GitHub อยู่แล้ว กรุณาใช้ชื่ออื่น<br>→ **มี branch ชื่อนี้บน GitHub อยู่แล้ว กรุณาเลือกชื่ออื่น** |
| `branchDlg.error.aiLimit` | AI usage limit reached. Try again later or enter a branch name manually.<br>_(คงเดิม)_ | ใช้ AI ครบโควตาแล้ว กรุณาลองใหม่ภายหลัง หรือพิมพ์ชื่อ branch เอง<br>→ **มีการใช้งาน AI ครบโควตาแล้ว กรุณาลองใหม่อีกครั้งในภายหลัง หรือระบุชื่อ branch ด้วยตนเอง** |
| `branchDlg.error.aiUnavailable` | AI naming is unavailable. Enter a branch name manually.<br>_(คงเดิม)_ | ขณะนี้ใช้ AI ตั้งชื่อไม่ได้ กรุณาพิมพ์ชื่อ branch เอง<br>→ **ไม่สามารถใช้ AI ตั้งชื่อได้ในขณะนี้ กรุณาระบุชื่อ branch ด้วยตนเอง** |
| `branchDlg.error.aiInvalid` | AI could not provide a valid branch name. Enter one manually or try again.<br>_(คงเดิม)_ | AI ตั้งชื่อ branch ที่ใช้ได้ไม่สำเร็จ กรุณาพิมพ์ชื่อเองหรือลองใหม่<br>→ **AI ไม่สามารถเสนอชื่อ branch ที่ถูกต้องได้ กรุณาระบุชื่อด้วยตนเองหรือลองใหม่อีกครั้ง** |

### Merge และ CI (เปลี่ยน 62 จาก 88)

| Key | English | ไทย |
| --- | --- | --- |
| `merge.noCommits` | This branch has no commits that {base} does not already have.<br>→ **This branch has no commits that are not already in {base}.** | branch นี้ไม่มี commit ใหม่ที่ {base} ยังไม่มี<br>→ **branch นี้ไม่มี commit ที่ยังไม่อยู่ใน {base}** |
| `merge.branchGone` | This branch no longer exists on GitHub.<br>_(คงเดิม)_ | ไม่มี branch นี้บน GitHub แล้ว<br>→ **ไม่พบ branch นี้บน GitHub แล้ว** |
| `merge.notOpened` | Review the changes, then open a pull request into {base}.<br>→ **Please review the changes, then open a pull request into {base}.** | ตรวจการเปลี่ยนแปลง แล้วเปิด pull request เข้า {base}<br>→ **กรุณาตรวจสอบการเปลี่ยนแปลง แล้วเปิด pull request เข้า {base}** |
| `merge.closed` | The previous pull request was closed without merging. You can open a new one into {base}.<br>→ **The previous pull request was closed without being merged. You may open a new one into {base}.** | pull request ก่อนหน้าถูกปิดโดยไม่ได้ merge คุณเปิดใหม่เข้า {base} ได้<br>→ **pull request ก่อนหน้าถูกปิดโดยไม่ได้ merge คุณสามารถเปิดรายการใหม่เข้า {base} ได้** |
| `merge.again` | The previous pull request was merged, but this branch has new commits. You can open a new one into {base}.<br>→ **The previous pull request was merged, but this branch has new commits. You may open a new one into {base}.** | pull request ก่อนหน้า merge แล้ว แต่ branch นี้มี commit ใหม่ คุณเปิด pull request ใหม่เข้า {base} ได้<br>→ **pull request ก่อนหน้าได้รับการ merge แล้ว แต่ branch นี้มี commit ใหม่ คุณสามารถเปิด pull request ใหม่เข้า {base} ได้** |
| `merge.retargeted` | The pull request is open but no longer targets {base}. Continue on GitHub.<br>→ **The pull request is open but no longer targets {base}. Please continue on GitHub.** | pull request ยังเปิดอยู่ แต่ไม่ได้ชี้ไปที่ {base} แล้ว กรุณาทำต่อบน GitHub<br>→ **pull request ยังเปิดอยู่ แต่ไม่ได้กำหนดปลายทางเป็น {base} แล้ว กรุณาดำเนินการต่อบน GitHub** |
| `merge.baseMissing` | The base branch {base} no longer exists on GitHub.<br>_(คงเดิม)_ | ไม่มี base branch {base} บน GitHub แล้ว<br>→ **ไม่พบ base branch {base} บน GitHub แล้ว** |
| `merge.noMethods` | This repository does not allow any merge method that Refline supports.<br>→ **This repository does not allow any merge method supported by Refline.** | repository นี้ไม่อนุญาตวิธี merge ที่ Refline รองรับ<br>→ **repository นี้ไม่อนุญาตให้ใช้วิธี merge ที่ Refline รองรับ** |
| `merge.error.base_branch_unavailable` | The base branch no longer exists on GitHub.<br>_(คงเดิม)_ | ไม่มี base branch นี้บน GitHub แล้ว<br>→ **ไม่พบ base branch นี้บน GitHub แล้ว** |
| `merge.checking` | GitHub is checking for conflicts…<br>_(คงเดิม)_ | GitHub กำลังตรวจ conflict…<br>→ **GitHub กำลังตรวจสอบ conflict…** |
| `merge.checkStalled` | GitHub has not finished checking for conflicts.<br>→ **GitHub has not completed the conflict check.** | GitHub ยังตรวจ conflict ไม่เสร็จ<br>→ **GitHub ยังตรวจสอบ conflict ไม่เสร็จสิ้น** |
| `merge.clean` | No conflicts with {base}.<br>→ **There are no conflicts with {base}.** | ไม่มี conflict กับ {base}<br>_(คงเดิม)_ |
| `merge.conflictHelp` | Resolve the conflicts on GitHub or on your computer, then push the result. This page updates by itself.<br>→ **Please resolve the conflicts on GitHub or on your computer, then push the result. This page will update automatically.** | แก้ conflict บน GitHub หรือบนเครื่องของคุณ แล้ว push จากนั้นหน้านี้จะอัปเดตเอง<br>→ **กรุณาแก้ไข conflict บน GitHub หรือบนเครื่องของคุณ แล้ว push ผลลัพธ์ หน้านี้จะอัปเดตโดยอัตโนมัติ** |
| `merge.conflictLocal` | To resolve them in the local repository, run these commands, fix the files, then commit and push.<br>→ **To resolve the conflicts in the local repository, run the following commands, edit the files, then commit and push.** | ถ้าจะแก้บนเครื่อง ให้รันคำสั่งเหล่านี้ แก้ไฟล์ แล้ว commit และ push<br>→ **หากต้องการแก้ไขใน repository บนเครื่อง ให้เรียกใช้คำสั่งต่อไปนี้ แก้ไขไฟล์ แล้ว commit และ push** |
| `merge.resolveOnGithub` | Resolve on GitHub<br>_(คงเดิม)_ | แก้บน GitHub<br>→ **แก้ไขบน GitHub** |
| `merge.method.merge.hint` | Keeps every commit and adds a merge commit<br>→ **Retains every commit and adds a merge commit** | เก็บทุก commit และเพิ่ม merge commit<br>→ **คงทุก commit ไว้และเพิ่ม merge commit** |
| `merge.method.squash` | Squash into one commit<br>_(คงเดิม)_ | Squash รวมเป็น commit เดียว<br>→ **รวมเป็น commit เดียว (Squash)** |
| `merge.method.squash.hint` | The base branch gets one commit for the whole task<br>→ **Adds a single commit for the entire task to the base branch** | base branch จะได้ commit เดียวสำหรับทั้งงาน<br>→ **เพิ่ม commit เดียวสำหรับงานทั้งหมดใน base branch** |
| `merge.method.rebase.hint` | Replays the commits without a merge commit<br>→ **Reapplies the commits without a merge commit** | นำ commit ไปต่อใหม่โดยไม่มี merge commit<br>→ **นำ commit ไปต่อบน base branch โดยไม่สร้าง merge commit** |
| `merge.moveDone` | Move task to Done<br>→ **Move task to Completed** | ย้ายงานไปเสร็จสิ้น<br>→ **ย้ายงานไปยังเสร็จสิ้น** |
| `merge.autoDone` | The task is in Merged. It moves to Done when CI passes.<br>→ **The task is in Merged. It will move to Completed when CI passes.** | งานอยู่ใน Merge แล้ว และจะย้ายไปเสร็จแล้วเมื่อ CI ผ่าน<br>→ **งานอยู่ในสถานะ Merge แล้ว และจะย้ายไปยังเสร็จสิ้นเมื่อ CI ผ่าน** |
| `merge.remaining.one` | {count} other branch of this task is not merged yet.<br>→ **{count} other branch of this task has not been merged.** | งานนี้ยังมีอีก {count} branch ที่ยังไม่ได้ merge<br>→ **งานนี้มี branch อื่นที่ยังไม่ได้ merge อีก {count} รายการ** |
| `merge.remaining.many` | {count} other branches of this task are not merged yet.<br>→ **{count} other branches of this task have not been merged.** | งานนี้ยังมีอีก {count} branch ที่ยังไม่ได้ merge<br>→ **งานนี้มี branch อื่นที่ยังไม่ได้ merge อีก {count} รายการ** |
| `merge.unconfirmed` | The result is not confirmed by GitHub yet. Check the status before trying again.<br>→ **GitHub has not yet confirmed the result. Please check the status before trying again.** | ยังไม่มีผลยืนยันจาก GitHub กรุณาตรวจสอบสถานะก่อนลองใหม่<br>→ **GitHub ยังไม่ยืนยันผล กรุณาตรวจสอบสถานะก่อนลองใหม่อีกครั้ง** |
| `merge.headChanged` | The branch has new commits. Review the updated changes, then merge again.<br>→ **The branch has new commits. Please review the updated changes, then merge again.** | branch นี้มี commit ใหม่ กรุณาตรวจการเปลี่ยนแปลงล่าสุด แล้วกด merge อีกครั้ง<br>→ **branch นี้มี commit ใหม่ กรุณาตรวจสอบการเปลี่ยนแปลงล่าสุด แล้ว merge อีกครั้ง** |
| `merge.files.one` | {count} changed file<br>_(คงเดิม)_ | {count} ไฟล์ที่เปลี่ยน<br>→ **ไฟล์ที่เปลี่ยนแปลง {count} ไฟล์** |
| `merge.files.many` | {count} changed files<br>_(คงเดิม)_ | {count} ไฟล์ที่เปลี่ยน<br>→ **ไฟล์ที่เปลี่ยนแปลง {count} ไฟล์** |
| `merge.truncated` | Showing the first {shown}. See GitHub for the rest.<br>→ **Showing the first {shown} items. View the remainder on GitHub.** | แสดง {shown} รายการแรก ดูส่วนที่เหลือบน GitHub<br>→ **แสดง {shown} รายการแรก กรุณาดูส่วนที่เหลือบน GitHub** |
| `merge.error.github_permission_required` | Refline does not have permission to manage pull requests in this repository. The owner of the GitHub App installation may need to approve it on GitHub.<br>→ **Refline does not have permission to manage pull requests in this repository. The owner of the GitHub App installation may need to approve this permission on GitHub.** | Refline ยังไม่ได้รับสิทธิ์จัดการ pull request ของ repository นี้ เจ้าของการติดตั้ง GitHub App อาจต้องอนุมัติสิทธิ์บน GitHub ก่อน<br>→ **Refline ไม่มีสิทธิ์จัดการ pull request ของ repository นี้ เจ้าของการติดตั้ง GitHub App อาจต้องอนุมัติสิทธิ์บน GitHub** |
| `merge.ci.failed` | CI failed: {failed} of {total}.<br>→ **CI failed: {failed} of {total} checks.** | CI ไม่ผ่าน {failed} จาก {total} รายการ<br>_(คงเดิม)_ |
| `merge.ci.failedHint` | You can still merge.<br>→ **Merging is still permitted.** | แต่ยัง merge ได้<br>→ **ยังสามารถ merge ได้** |
| `merge.ci.running` | CI is still running.<br>_(คงเดิม)_ | CI ยังรันไม่เสร็จ<br>→ **CI ยังทำงานไม่เสร็จสิ้น** |
| `merge.ci.runningHint` | You can wait or merge now.<br>→ **You may wait or merge now.** | รอก่อนหรือ merge เลยก็ได้<br>→ **คุณสามารถรอผลหรือ merge ได้ทันที** |
| `merge.ci.none` | This commit has no CI checks.<br>_(คงเดิม)_ | commit นี้ไม่มี CI<br>→ **commit นี้ไม่มีการตรวจสอบ CI** |
| `merge.ci.unavailable` | Could not read the CI result. Check it on GitHub before merging.<br>→ **Unable to read the CI result. Please check it on GitHub before merging.** | อ่านผล CI ไม่ได้ กรุณาดูบน GitHub ก่อน merge<br>→ **ไม่สามารถอ่านผล CI ได้ กรุณาตรวจสอบบน GitHub ก่อน merge** |
| `merge.ci.unavailableMerged` | Could not read the CI result. Check it on GitHub.<br>→ **Unable to read the CI result. Please check it on GitHub.** | อ่านผล CI ไม่ได้ กรุณาดูบน GitHub<br>→ **ไม่สามารถอ่านผล CI ได้ กรุณาตรวจสอบบน GitHub** |
| `merge.ci.waiting` | Waiting for CI to start…<br>_(คงเดิม)_ | กำลังรอ CI เริ่มรัน…<br>→ **กำลังรอให้ CI เริ่มทำงาน…** |
| `merge.ci.item.running` | Running<br>_(คงเดิม)_ | กำลังรัน<br>→ **กำลังทำงาน** |
| `merge.approval.help` | If you own {repository}, open the approval page and accept the new permissions. Otherwise, send the link to the owner. Then try again here.<br>→ **If you own {repository}, please open the approval page and accept the new permissions. Otherwise, send the link to the owner. Then try again here.** | ถ้าคุณเป็นเจ้าของ {repository} ให้เปิดหน้าอนุมัติแล้วกดยอมรับสิทธิ์ใหม่ ถ้าไม่ใช่ ให้ส่งลิงก์นี้ให้เจ้าของ แล้วกลับมาลองอีกครั้งที่นี่<br>→ **หากคุณเป็นเจ้าของ {repository} กรุณาเปิดหน้าอนุมัติและยอมรับสิทธิ์ใหม่ หากไม่ใช่ กรุณาส่งลิงก์นี้ให้เจ้าของ แล้วกลับมาลองใหม่อีกครั้งที่นี่** |
| `merge.approval.copied` | Link copied<br>→ **The link has been copied** | คัดลอกลิงก์แล้ว<br>_(คงเดิม)_ |
| `merge.approval.copyManual` | Select and copy the link manually.<br>→ **Please select and copy the link manually.** | เลือกและคัดลอกลิงก์ด้วยตัวเอง<br>→ **กรุณาเลือกและคัดลอกลิงก์ด้วยตนเอง** |
| `merge.error.merge_blocked` | GitHub blocked the merge. The rules of this repository may require a review or passing checks.<br>_(คงเดิม)_ | GitHub ไม่ให้ merge กฎของ repository นี้อาจต้องมีการ review หรือ check ที่ผ่านก่อน<br>→ **GitHub ระงับการ merge กฎของ repository นี้อาจกำหนดให้มีการ review หรือผ่านการตรวจสอบก่อน** |
| `merge.error.head_changed` | The branch has new commits. Review the updated changes, then merge again.<br>→ **The branch has new commits. Please review the updated changes, then merge again.** | branch นี้มี commit ใหม่ กรุณาตรวจการเปลี่ยนแปลงล่าสุด แล้วกด merge อีกครั้ง<br>→ **branch นี้มี commit ใหม่ กรุณาตรวจสอบการเปลี่ยนแปลงล่าสุด แล้ว merge อีกครั้ง** |
| `merge.error.github_denied` | GitHub denied this action. Your account may not be allowed to do it, or the GitHub App may need new permissions approved by the owner of its installation.<br>→ **GitHub denied this action. Your account may not have permission, or the owner of the GitHub App installation may need to approve new permissions.** | GitHub ไม่อนุญาตรายการนี้ บัญชีของคุณอาจไม่มีสิทธิ์ หรือเจ้าของการติดตั้ง GitHub App อาจต้องอนุมัติสิทธิ์ใหม่<br>→ **GitHub ไม่อนุญาตการดำเนินการนี้ บัญชีของคุณอาจไม่มีสิทธิ์ หรือเจ้าของการติดตั้ง GitHub App อาจต้องอนุมัติสิทธิ์ใหม่** |
| `merge.error.not_applied` | GitHub did not apply the earlier attempt. You can try again.<br>→ **GitHub did not apply the previous attempt. Please try again.** | GitHub ไม่ได้ทำรายการก่อนหน้า คุณลองใหม่ได้<br>→ **GitHub ไม่ได้ดำเนินการตามคำขอก่อนหน้า กรุณาลองใหม่อีกครั้ง** |
| `merge.error.action_in_progress` | Another attempt on this branch has no confirmed result yet. Check again in a minute.<br>→ **Another attempt on this branch has not been confirmed. Please check again in one minute.** | มีรายการอื่นบน branch นี้ที่ยังไม่มีผลยืนยัน กรุณาตรวจอีกครั้งในหนึ่งนาที<br>→ **การดำเนินการอื่นบน branch นี้ยังไม่ได้รับการยืนยันผล กรุณาตรวจสอบอีกครั้งใน 1 นาที** |
| `merge.error.pull_request_not_open` | This pull request is no longer open.<br>_(คงเดิม)_ | pull request นี้ไม่ได้เปิดอยู่แล้ว<br>→ **pull request นี้ไม่ได้อยู่ในสถานะเปิดแล้ว** |
| `merge.error.nothing_to_merge` | The branch has no commits to merge.<br>_(คงเดิม)_ | branch นี้ไม่มี commit ให้ merge<br>→ **branch นี้ไม่มี commit ที่ต้อง merge** |
| `merge.error.mergeability_unknown` | GitHub is still checking for conflicts. Try again shortly.<br>→ **GitHub is still checking for conflicts. Please try again shortly.** | GitHub ยังตรวจ conflict อยู่ กรุณาลองใหม่อีกสักครู่<br>→ **GitHub อยู่ระหว่างตรวจสอบ conflict กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `merge.error.merge_method_not_allowed` | The repository does not allow this merge method.<br>_(คงเดิม)_ | repository นี้ไม่อนุญาตวิธี merge นี้<br>→ **repository นี้ไม่อนุญาตให้ใช้วิธี merge ที่เลือก** |
| `merge.error.branch_not_ready` | The branch is not available on GitHub.<br>_(คงเดิม)_ | ใช้ branch นี้บน GitHub ไม่ได้<br>→ **branch นี้ไม่พร้อมใช้งานบน GitHub** |
| `merge.error.unmerged_commits` | The branch has commits that would be lost. Review them and type the branch name.<br>→ **The branch has commits that would be lost. Please review them and enter the branch name.** | branch นี้มี commit ที่จะหายไป กรุณาตรวจดูแล้วพิมพ์ชื่อ branch<br>→ **branch นี้มี commit ที่จะสูญหาย กรุณาตรวจสอบแล้วพิมพ์ชื่อ branch** |
| `merge.error.branch_changed` | The branch changed on GitHub, so it was not deleted. Review its commits again.<br>→ **The branch changed on GitHub and was not deleted. Please review its commits again.** | branch นี้เปลี่ยนไปบน GitHub จึงยังไม่ถูกลบ กรุณาตรวจ commit อีกครั้ง<br>→ **branch นี้มีการเปลี่ยนแปลงบน GitHub จึงยังไม่ถูกลบ กรุณาตรวจสอบ commit อีกครั้ง** |
| `merge.error.default_branch` | This is the default branch of the repository, so it cannot be deleted.<br>→ **This is the default branch of the repository and cannot be deleted.** | branch นี้เป็น default branch ของ repository จึงลบไม่ได้<br>→ **branch นี้เป็น default branch ของ repository จึงไม่สามารถลบได้** |
| `merge.error.branch_in_use` | An open pull request uses this branch, so it was not deleted.<br>_(คงเดิม)_ | มี pull request ที่เปิดอยู่ใช้ branch นี้ จึงยังไม่ถูกลบ<br>→ **branch นี้ถูกใช้งานโดย pull request ที่เปิดอยู่ จึงยังไม่ถูกลบ** |
| `merge.error.branch_protected` | This branch is protected on GitHub, so it was not deleted.<br>_(คงเดิม)_ | branch นี้ถูกป้องกันบน GitHub จึงยังไม่ถูกลบ<br>→ **branch นี้ได้รับการป้องกันบน GitHub จึงยังไม่ถูกลบ** |
| `merge.error.branch_exists` | GitHub already has a branch with this name at another commit, so nothing was changed.<br>→ **A branch with this name already exists on GitHub at another commit. No changes were made.** | GitHub มี branch ชื่อนี้ที่ commit อื่นอยู่แล้ว จึงไม่มีอะไรเปลี่ยนแปลง<br>→ **มี branch ชื่อนี้บน GitHub อยู่แล้ว โดยอ้างอิง commit อื่น จึงไม่มีการเปลี่ยนแปลงใด ๆ** |
| `merge.error.branch_reserved` | Another branch or an earlier creation attempt in Refline uses this name.<br>→ **This name is used by another branch or an earlier creation attempt in Refline.** | มี branch อื่นหรือการสร้างครั้งก่อนใน Refline ใช้ชื่อนี้อยู่<br>→ **ชื่อนี้ถูกใช้โดย branch อื่นหรือการสร้างครั้งก่อนใน Refline** |
| `merge.error.restore_unconfirmed` | The branch is on GitHub without the restored commit, so Refline cannot confirm this restore. Check the branch on GitHub.<br>→ **The branch exists on GitHub without the restored commit, so Refline cannot confirm the restoration. Please check the branch on GitHub.** | branch นี้อยู่บน GitHub แต่ไม่มี commit ที่กู้คืน Refline จึงยืนยันการกู้คืนครั้งนี้ไม่ได้ กรุณาตรวจ branch บน GitHub<br>→ **branch นี้อยู่บน GitHub แต่ไม่มี commit ที่กู้คืน Refline จึงไม่สามารถยืนยันการกู้คืนครั้งนี้ได้ กรุณาตรวจสอบ branch บน GitHub** |
| `merge.error.commit_unavailable` | GitHub no longer has the last commit of this branch, so it cannot be restored.<br>→ **The last commit of this branch is no longer available on GitHub, so the branch cannot be restored.** | GitHub ไม่มี commit ล่าสุดของ branch นี้แล้ว จึงกู้คืนไม่ได้<br>→ **ไม่พบ commit ล่าสุดของ branch นี้บน GitHub แล้ว จึงไม่สามารถกู้คืนได้** |
| `merge.error.branch_not_deleted` | This branch is not deleted anymore.<br>→ **This branch is no longer deleted.** | branch นี้ไม่ได้ถูกลบอยู่แล้ว<br>→ **branch นี้ไม่ได้อยู่ในสถานะถูกลบแล้ว** |
| `merge.error.restore_unavailable` | The last commit of this branch is not known, so it cannot be restored here.<br>→ **The last commit of this branch is unknown, so it cannot be restored here.** | ไม่ทราบ commit ล่าสุดของ branch นี้ จึงกู้คืนจากที่นี่ไม่ได้<br>→ **ไม่ทราบ commit ล่าสุดของ branch นี้ จึงไม่สามารถกู้คืนจากที่นี่ได้** |

### การแจ้งเตือน (เปลี่ยน 21 จาก 28)

| Key | English | ไทย |
| --- | --- | --- |
| `notify.intro` | Send messages to a Discord or Slack channel when something happens to a branch.<br>→ **Send messages to a Discord or Slack channel when branch events occur.** | ส่งข้อความไปยังช่อง Discord หรือ Slack เมื่อมีเหตุการณ์เกิดขึ้นกับ branch<br>→ **ส่งข้อความไปยังช่อง Discord หรือ Slack เมื่อเกิดเหตุการณ์กับ branch** |
| `notify.privacy` | Messages contain the repository, branch names, task ID, task title and a link. They leave Refline, and everyone in the channel can read them.<br>→ **Messages contain the repository, branch names, task ID, task title and a link. This information is sent outside Refline and can be read by everyone in the channel.** | ข้อความมีชื่อ repository ชื่อ branch รหัสงาน ชื่องาน และลิงก์ ข้อมูลนี้จะออกไปนอก Refline และทุกคนในช่องอ่านได้<br>→ **ข้อความประกอบด้วยชื่อ repository ชื่อ branch รหัสงาน ชื่องาน และลิงก์ ข้อมูลนี้จะถูกส่งออกนอก Refline และทุกคนในช่องสามารถอ่านได้** |
| `notify.conflictNote` | Refline notices a conflict only when someone opens the merge view of the branch.<br>→ **Refline detects a conflict only when a user opens the merge view of the branch.** | Refline พบ conflict เมื่อมีคนเปิดหน้า merge ของ branch เท่านั้น<br>→ **Refline จะตรวจพบ conflict เมื่อมีผู้ใช้เปิดหน้า merge ของ branch เท่านั้น** |
| `notify.status.on` | On<br>→ **Enabled** | เปิด<br>→ **เปิดใช้งาน** |
| `notify.status.off` | Off<br>→ **Disabled** | ปิด<br>→ **ปิดใช้งาน** |
| `notify.url.help` | Create an incoming webhook for the channel and paste its URL. It starts with {example}<br>→ **Create an incoming webhook for the channel and paste its URL here. The URL starts with {example}** | สร้าง incoming webhook ของช่อง แล้ววาง URL ที่นี่ URL ขึ้นต้นด้วย {example}<br>→ **กรุณาสร้าง incoming webhook ของช่อง แล้ววาง URL ที่นี่ โดย URL ขึ้นต้นด้วย {example}** |
| `notify.url.keep` | A URL is saved and cannot be shown again. Leave this empty to keep it.<br>→ **A URL has been saved and cannot be displayed again. Leave this field empty to keep it.** | บันทึก URL ไว้แล้วและแสดงซ้ำไม่ได้ เว้นว่างไว้หากต้องการใช้ URL เดิม<br>→ **ระบบบันทึก URL ไว้แล้วและไม่สามารถแสดงซ้ำได้ หากต้องการใช้ URL เดิม กรุณาเว้นว่างไว้** |
| `notify.url.invalid` | Paste the complete webhook URL. It starts with {example}<br>→ **Please enter the complete webhook URL. It starts with {example}** | กรุณาวาง webhook URL ให้ครบ URL ขึ้นต้นด้วย {example}<br>→ **กรุณาระบุ webhook URL ให้ครบถ้วน โดย URL ขึ้นต้นด้วย {example}** |
| `notify.event.merged` | A branch is merged<br>_(คงเดิม)_ | branch ถูก merge<br>→ **branch ได้รับการ merge** |
| `notify.event.conflict` | A merge conflict is found<br>→ **A merge conflict is detected** | พบ merge conflict<br>→ **ตรวจพบ merge conflict** |
| `notify.saved` | {name} settings saved<br>→ **The {name} settings have been saved** | บันทึกการตั้งค่า {name} แล้ว<br>_(คงเดิม)_ |
| `notify.removed` | {name} removed<br>→ **{name} has been removed** | ลบ {name} แล้ว<br>_(คงเดิม)_ |
| `notify.test` | Send test<br>→ **Send test message** | ส่งข้อความทดสอบ<br>_(คงเดิม)_ |
| `notify.test.saveFirst` | Save your changes first<br>→ **Please save your changes first** | กรุณาบันทึกการเปลี่ยนแปลงก่อน<br>_(คงเดิม)_ |
| `notify.test.sent` | Test message sent to {name}<br>→ **A test message has been sent to {name}** | ส่งข้อความทดสอบไปยัง {name} แล้ว<br>_(คงเดิม)_ |
| `notify.test.failed` | {name} did not accept the test message. Try again later.<br>→ **{name} did not accept the test message. Please try again later.** | {name} ไม่รับข้อความทดสอบ กรุณาลองใหม่ภายหลัง<br>→ **{name} ไม่รับข้อความทดสอบ กรุณาลองใหม่อีกครั้งในภายหลัง** |
| `notify.test.disabled` | {name} no longer accepts this URL, so notifications were turned off.<br>→ **{name} no longer accepts this URL. Notifications have been disabled.** | {name} ไม่รับ URL นี้แล้ว ระบบจึงปิดการแจ้งเตือน<br>→ **{name} ไม่รับ URL นี้แล้ว ระบบจึงปิดใช้งานการแจ้งเตือน** |
| `notify.reason.denied` | Notifications were turned off because the provider refused the saved URL. Save a new URL to continue.<br>→ **Notifications were disabled because the provider refused the saved URL. Please save a new URL to continue.** | ระบบปิดการแจ้งเตือนเพราะผู้ให้บริการปฏิเสธ URL ที่บันทึกไว้ กรุณาบันทึก URL ใหม่เพื่อใช้งานต่อ<br>→ **ระบบปิดใช้งานการแจ้งเตือนเนื่องจากผู้ให้บริการปฏิเสธ URL ที่บันทึกไว้ กรุณาบันทึก URL ใหม่เพื่อใช้งานต่อ** |
| `notify.reason.gone` | Notifications were turned off because the webhook or its channel no longer exists. Save a new URL to continue.<br>→ **Notifications were disabled because the webhook or its channel no longer exists. Please save a new URL to continue.** | ระบบปิดการแจ้งเตือนเพราะ webhook หรือช่องนี้ไม่มีอยู่แล้ว กรุณาบันทึก URL ใหม่เพื่อใช้งานต่อ<br>→ **ระบบปิดใช้งานการแจ้งเตือนเนื่องจากไม่พบ webhook หรือช่องนี้แล้ว กรุณาบันทึก URL ใหม่เพื่อใช้งานต่อ** |
| `notify.reason.unreadable` | Notifications were turned off because the saved URL could not be read. Save a new URL to continue.<br>→ **Notifications were disabled because the saved URL could not be read. Please save a new URL to continue.** | ระบบปิดการแจ้งเตือนเพราะอ่าน URL ที่บันทึกไว้ไม่ได้ กรุณาบันทึก URL ใหม่เพื่อใช้งานต่อ<br>→ **ระบบปิดใช้งานการแจ้งเตือนเนื่องจากไม่สามารถอ่าน URL ที่บันทึกไว้ได้ กรุณาบันทึก URL ใหม่เพื่อใช้งานต่อ** |
| `notify.remove.message` | Refline deletes the saved URL and any waiting messages. The webhook in {name} stays until you delete it there.<br>→ **Refline will delete the saved URL and any pending messages. The webhook in {name} will remain until you delete it there.** | Refline จะลบ URL ที่บันทึกไว้และข้อความที่รอส่ง ส่วน webhook ใน {name} จะยังอยู่จนกว่าคุณจะลบที่นั่น<br>→ **Refline จะลบ URL ที่บันทึกไว้และข้อความที่รอส่ง ส่วน webhook ใน {name} จะยังคงอยู่จนกว่าคุณจะลบที่ปลายทาง** |

## ข้อความที่คงเดิม

### เมนู เข้าสู่ระบบ และข้อความทั่วไป

| Key | English | ไทย |
| --- | --- | --- |
| `locale.switchTo` | Switch language to {language} | เปลี่ยนภาษาเป็น {language} |
| `locale.name.en` | English | English |
| `locale.name.th` | ไทย | ไทย |
| `nav.group.workspace` | Workspace | พื้นที่ทำงาน |
| `nav.group.development` | Development | การพัฒนา |
| `nav.overview` | Overview | ภาพรวม |
| `nav.myTasks` | My tasks | งานของฉัน |
| `nav.activity` | Activity | กิจกรรม |
| `nav.branches` | Branches | Branch |
| `nav.members` | Members | สมาชิก |
| `nav.sidebar` | Sidebar | แถบด้านข้าง |
| `nav.openMenu` | Open menu | เปิดเมนู |
| `nav.closeMenu` | Close menu | ปิดเมนู |
| `nav.menu` | Menu | เมนู |
| `nav.loadingPage` | Loading page… | กำลังโหลดหน้า… |
| `account.language` | Language | ภาษา |
| `account.theme` | Theme | ธีม |
| `account.signOut` | Sign out | ออกจากระบบ |
| `account.signingOut` | Signing out… | กำลังออกจากระบบ… |
| `search.tasks` | Search tasks | ค้นหางาน |
| `search.placeholder` | Search | ค้นหา |
| `login.tagline1` | From task to | จากงานสู่ |
| `login.tagline2` | branch. | branch |
| `login.continue` | Continue with GitHub | ดำเนินการต่อด้วย GitHub |
| `common.cancel` | Cancel | ยกเลิก |
| `common.close` | Close | ปิด |
| `common.closeDialog` | Close dialog | ปิดหน้าต่าง |
| `toast.dismiss` | Dismiss notification | ปิดการแจ้งเตือน |
| `common.loading` | Loading… | กำลังโหลด… |
| `common.save` | Save changes | บันทึกการเปลี่ยนแปลง |
| `common.saving` | Saving… | กำลังบันทึก… |
| `common.delete` | Delete | ลบ |
| `common.done` | Done | เสร็จสิ้น |
| `common.name` | Name | ชื่อ |
| `unavailable.body` | Please try again. | กรุณาลองใหม่อีกครั้ง |
| `time.justNow` | just now | เมื่อสักครู่ |
| `theme.light` | Light | สว่าง |
| `theme.dark` | Dark | มืด |
| `theme.system` | System | ตามระบบ |
| `common.creating` | Creating… | กำลังสร้าง… |

### ข้อผิดพลาดจาก API

| Key | English | ไทย |
| --- | --- | --- |
| `api.invalidRequest` | Invalid request | คำขอไม่ถูกต้อง |
| `api.invalidAuthRequest` | Invalid authentication request | คำขอยืนยันตัวตนไม่ถูกต้อง |
| `api.invalidWorkspaceRequest` | Invalid workspace request | คำขอเกี่ยวกับพื้นที่ทำงานไม่ถูกต้อง |
| `api.githubSignIn` | Sign in with GitHub again to continue | กรุณาเข้าสู่ระบบด้วย GitHub อีกครั้งเพื่อดำเนินการต่อ |
| `api.notFound` | Resource not found | ไม่พบข้อมูลที่ต้องการ |
| `api.workspaceNotFound` | Workspace not found | ไม่พบพื้นที่ทำงาน |
| `api.slugExists` | Workspace slug already exists | มีพื้นที่ทำงานที่ใช้ slug นี้แล้ว |
| `api.authUnavailable` | Authentication service unavailable | ระบบยืนยันตัวตนไม่พร้อมใช้งาน กรุณาลองใหม่อีกครั้ง |
| `api.serviceUnavailable` | Service unavailable | ระบบไม่พร้อมใช้งาน กรุณาลองใหม่อีกครั้ง |
| `api.workspaceUnavailable` | Workspace service unavailable | ระบบพื้นที่ทำงานไม่พร้อมใช้งาน กรุณาลองใหม่อีกครั้ง |
| `api.unexpectedAuthResponse` | Unexpected authentication response | ระบบยืนยันตัวตนตอบกลับไม่ถูกต้อง กรุณาลองใหม่อีกครั้ง |
| `api.unexpectedResponse` | Unexpected API response | ระบบตอบกลับไม่ถูกต้อง กรุณาลองใหม่อีกครั้ง |
| `api.branchKeyMismatch` | The idempotency key belongs to another request | คำขอนี้ซ้ำกับคำขออื่น กรุณาปิดหน้าต่างแล้วเริ่มใหม่ |
| `api.unmergedCommits` | The branch has commits that were not merged | branch นี้มี commit ที่ยังไม่ได้ merge |
| `api.branchNotDeleted` | The branch is not deleted | branch นี้ไม่ได้ถูกลบ |
| `api.restoreUnavailable` | The last commit of the branch is not known | ไม่ทราบ commit ล่าสุดของ branch นี้ |
| `api.pullExists` | This branch already has an open pull request | branch นี้มี pull request ที่เปิดอยู่แล้ว |
| `api.pullNotOpen` | This branch has no open pull request for its base branch | branch นี้ไม่มี pull request ที่เปิดอยู่สำหรับ base branch |
| `api.mergeConflict` | The branch has conflicts with its base branch | branch นี้มี conflict กับ base branch |
| `api.alreadyMember` | This user is already a workspace member | ผู้ใช้นี้เป็นสมาชิกของพื้นที่ทำงานอยู่แล้ว |
| `api.githubUserNotFound` | GitHub user not found | ไม่พบผู้ใช้ GitHub นี้ |
| `api.alreadyConnected` | Repository is already connected | repository นี้เชื่อมต่ออยู่แล้ว |
| `api.restoreInactive` | Repository is not active. Reconnect it to restore the task | repository นี้ไม่พร้อมใช้งาน กรุณาเชื่อมต่ออีกครั้งเพื่อกู้คืนงาน |

### พื้นที่ทำงานและการตั้งค่า

| Key | English | ไทย |
| --- | --- | --- |
| `workspace.one` | Workspace | พื้นที่ทำงาน |
| `workspace.many` | Workspaces | พื้นที่ทำงานทั้งหมด |
| `workspace.loading` | Loading workspace… | กำลังโหลดพื้นที่ทำงาน… |
| `workspace.loadingRepositories` | Loading repositories… | กำลังโหลด repository… |
| `workspaces.heading` | Workspaces | พื้นที่ทำงาน |
| `workspaces.new` | New workspace | สร้างพื้นที่ทำงาน |
| `workspaces.loading` | Loading workspaces… | กำลังโหลดพื้นที่ทำงาน… |
| `workspaces.empty.title` | No workspaces yet | ยังไม่มีพื้นที่ทำงาน |
| `workspaces.all` | All workspaces | พื้นที่ทำงานทั้งหมด |
| `workspaces.search` | Search workspaces | ค้นหาพื้นที่ทำงาน |
| `workspaces.view` | Workspace view | มุมมองพื้นที่ทำงาน |
| `workspaces.view.grid` | Grid view | มุมมองตาราง |
| `workspaces.view.list` | List view | มุมมองรายการ |
| `workspaces.expired.title` | Session expired | เซสชันหมดอายุ |
| `workspaces.create.title` | Create workspace | สร้างพื้นที่ทำงาน |
| `workspaces.create.creating` | Creating… | กำลังสร้าง… |
| `workspaces.created` | {name} created | สร้าง {name} แล้ว |
| `workspaces.create.repository` | GitHub repository | GitHub repository |
| `workspaces.create.manageApp` | Manage GitHub App | จัดการ GitHub App |
| `workspaces.lastOpenedLabel` | Last opened workspace | พื้นที่ทำงานที่เปิดล่าสุด |
| `workspaces.featuredLabel` | Featured workspace | พื้นที่ทำงานแนะนำ |
| `workspaces.open` | Open workspace | เปิดพื้นที่ทำงาน |
| `workspaces.openNamed` | Open {name} | เปิด {name} |
| `workspaces.details.view` | View workspace details | ดูรายละเอียดพื้นที่ทำงาน |
| `workspaces.details.viewNamed` | View details of {name} | ดูรายละเอียดของ {name} |
| `workspaces.membersOf` | Members of {name} | สมาชิกของ {name} |
| `count.repository.one` | {count} repository | {count} repository |
| `count.repository.many` | {count} repositories | {count} repository |
| `details.title` | Workspace details | รายละเอียดพื้นที่ทำงาน |
| `details.delete` | Delete workspace | ลบพื้นที่ทำงาน |
| `details.deleted` | {name} deleted | ลบ {name} แล้ว |
| `settings.general` | General | ทั่วไป |
| `settings.integrations` | Integrations | การเชื่อมต่อ |
| `settings.notifications` | Notifications | การแจ้งเตือน |
| `settings.profile` | Profile | โปรไฟล์ |
| `settings.saved` | Settings saved | บันทึกการตั้งค่าแล้ว |
| `settings.workspaceName` | Workspace name | ชื่อพื้นที่ทำงาน |
| `settings.branchTemplate` | Branch naming template | รูปแบบชื่อ branch |
| `settings.branchTemplateExample` | Example: | ตัวอย่าง: |
| `settings.appearance` | Appearance | การแสดงผล |
| `settings.profile.personal` | Personal profile | โปรไฟล์ส่วนตัว |
| `settings.profile.viewGithub` | View GitHub profile | ดูโปรไฟล์ GitHub |
| `settings.account` | Account | บัญชี |
| `settings.account.signOutHelp` | Sign out of Refline on this device. | ออกจากระบบ Refline บนอุปกรณ์นี้ |

### สมาชิกและคำเชิญ

| Key | English | ไทย |
| --- | --- | --- |
| `role.owner` | Owner | เจ้าของ |
| `role.admin` | Admin | ผู้ดูแล |
| `role.admin.hint` | Manages members, repositories and settings | จัดการสมาชิก repository และการตั้งค่า |
| `role.member` | Member | สมาชิก |
| `inviteStatus.expired` | Expired | หมดอายุ |
| `inviteStatus.revoked` | Revoked | เพิกถอนแล้ว |
| `access.granted` | Access confirmed | ยืนยันสิทธิ์แล้ว |
| `access.unknown` | Outcome unknown | ไม่ทราบผลลัพธ์ |
| `access.revoked` | Withdrawn | ถอนแล้ว |
| `members.title` | Members | สมาชิก |
| `members.searchLabel` | Search members | ค้นหาสมาชิก |
| `members.roleFilter` | Role | บทบาท |
| `members.allRoles` | All roles | ทุกบทบาท |
| `members.loading` | Loading members… | กำลังโหลดสมาชิก… |
| `members.joined` | Joined {date} | เข้าร่วมเมื่อ {date} |
| `members.roleOf` | Role of {name} | บทบาทของ {name} |
| `members.invite` | Invite member | เชิญสมาชิก |
| `members.tab.members` | Members | สมาชิก |
| `members.tab.invitations` | Invitations | คำเชิญ |
| `members.manageOnGithub` | Manage access on GitHub · {repository} | จัดการสิทธิ์บน GitHub · {repository} |
| `members.permissions` | Permissions: | สิทธิ์: |
| `myInvites.title` | Invitations for you | คำเชิญสำหรับคุณ |
| `myInvites.join` | Join a workspace as {role} | เข้าร่วมพื้นที่ทำงานในบทบาท {role} |
| `myInvites.joinButton` | Join workspace | เข้าร่วมพื้นที่ทำงาน |
| `myInvites.joining` | Joining… | กำลังเข้าร่วม… |
| `invites.title` | Invitations | คำเชิญ |
| `invites.loading` | Loading invitations… | กำลังโหลดคำเชิญ… |
| `invites.write` | Write | เขียน |
| `invites.read` | Read | อ่าน |
| `invites.revoke` | Revoke | เพิกถอน |
| `invites.revokeLabel` | Revoke invitation for {name} | เพิกถอนคำเชิญของ {name} |
| `invites.revoke.title` | Revoke invitation | เพิกถอนคำเชิญ |
| `invite.title` | Invite member | เชิญสมาชิก |
| `invite.created` | Invitation created | สร้างคำเชิญแล้ว |
| `invite.repositoryFallback` | Repository | Repository |
| `invite.username` | GitHub username | ชื่อผู้ใช้ GitHub |
| `invite.role` | Workspace role | บทบาทในพื้นที่ทำงาน |
| `invite.pull` | Read | อ่าน |
| `invite.push` | Write | เขียน |
| `invite.send` | Send invitation | ส่งคำเชิญ |
| `ghm.enable` | Enable GitHub membership | เปิดใช้การจัดการสมาชิกผ่าน GitHub |

### งานและบอร์ด

| Key | English | ไทย |
| --- | --- | --- |
| `tasks.count` | {count} tasks | {count} งาน |
| `status.merged` | Merged | Merge แล้ว |
| `mergeState.failed` | CI failed | CI ไม่ผ่าน |
| `mergeState.passed` | CI passed | CI ผ่านแล้ว |
| `mergeState.none` | No CI | ไม่มี CI |
| `priority.urgent` | Urgent | เร่งด่วน |
| `priority.high` | High | สูง |
| `priority.medium` | Medium | ปานกลาง |
| `priority.low` | Low | ต่ำ |
| `task.new` | New task | งานใหม่ |
| `task.edit` | Edit {id} | แก้ไข {id} |
| `task.move.title` | Move {id} | ย้าย {id} |
| `task.move.to` | Move to repository | ย้ายไปยัง repository |
| `task.move.select` | Select a repository | เลือก repository |
| `task.move.moving` | Moving… | กำลังย้าย… |
| `task.move.submit` | Move task | ย้ายงาน |
| `task.title` | Title | หัวข้อ |
| `task.description` | Description | รายละเอียด |
| `task.type` | Task type | ประเภทงาน |
| `task.status` | Status | สถานะ |
| `task.assignee` | Assignee | ผู้รับผิดชอบ |
| `task.you` | (you) | (คุณ) |
| `task.previousAssignee` | Previous assignee | ผู้รับผิดชอบเดิม |
| `task.create` | Create task | สร้างงาน |
| `tasks.assignees` | Assignees | ผู้รับผิดชอบ |
| `tasks.openLabel` | Open {id} {title} | เปิด {id} {title} |
| `tasks.statusOf` | Status of {id} | สถานะของ {id} |
| `tasks.taskStatus` | Task status | สถานะงาน |
| `tasks.restore` | Restore | กู้คืน |
| `tasks.restoreLabel` | Restore {id} | กู้คืน {id} |
| `tasks.edit` | Edit task | แก้ไขงาน |
| `tasks.moving` | Moving task… | กำลังย้ายงาน… |
| `tasks.properties` | Properties | คุณสมบัติ |
| `tasks.view` | Task view | มุมมองงาน |
| `tasks.view.board` | Board | บอร์ด |
| `tasks.view.list` | List | รายการ |
| `tasks.view.archived` | Archived | คลังงาน |
| `tasks.filter` | Filter | ตัวกรอง |
| `tasks.filter.active` |  active |  ที่ใช้งานอยู่ |
| `tasks.sort` | Sort tasks | เรียงลำดับงาน |
| `sort.newest` | Newest | ใหม่ล่าสุด |
| `sort.position` | Board order | ลำดับบนบอร์ด |
| `sort.title` | Title | หัวข้อ |
| `tasks.allStatuses` | All statuses | ทุกสถานะ |
| `tasks.clearFilters` | Clear filters | ล้างตัวกรอง |
| `tasks.none.title` | No tasks found | ไม่พบงาน |
| `tasks.boardStatus` | Board status | สถานะบนบอร์ด |
| `tasks.noTasks` | No tasks | ไม่มีงาน |
| `tasks.addToColumn` | Add {status} task | เพิ่มงานสถานะ {status} |
| `tasks.add` | Add task | เพิ่มงาน |
| `tasks.addTo` |  to {status} |  ในสถานะ {status} |
| `tasks.group.today` | Today | วันนี้ |
| `tasks.detailsOf` | Details of {id} | รายละเอียดของ {id} |
| `tasks.details` | Task details | รายละเอียดงาน |

### ภาพรวมและกิจกรรม

| Key | English | ไทย |
| --- | --- | --- |
| `overview.recent` | Recent activity | กิจกรรมล่าสุด |
| `overview.loadingActivity` | Loading activity… | กำลังโหลดกิจกรรม… |
| `overview.loadingTasks` | Loading tasks… | กำลังโหลดงาน… |
| `overview.summary` | {open}, {attention} | {open} · {attention} |
| `map.scope` | Branches shown | branch ที่แสดง |
| `map.open` | Open only | เฉพาะที่เปิดอยู่ |
| `map.created` | Created {date}. | สร้างเมื่อ {date} |
| `attention.ci` | Task CI failed | CI ของงานไม่ผ่าน |
| `attention.today` | Due today | ครบกำหนดวันนี้ |
| `activity.filter.all` | All activity | กิจกรรมทั้งหมด |
| `activity.filter.tasks` | Tasks | งาน |
| `activity.filter.repositories` | Repositories | Repository |
| `activity.filter.branches` | Branches | Branch |
| `activity.filter.members` | Members | สมาชิก |
| `activity.type` | Activity type | ประเภทกิจกรรม |
| `activity.today` | Today | วันนี้ |
| `activity.yesterday` | Yesterday | เมื่อวาน |
| `outcome.success` | Succeeded | สำเร็จ |
| `action.task.created` | created a task | สร้างงาน |
| `action.task.restored` | restored a task | กู้คืนงานจากคลัง |
| `action.label.created` | created a label | สร้างป้ายกำกับ |
| `action.repository.connected` | connected a repository | เชื่อมต่อ repository |
| `action.repository.disconnected` | disconnected a repository | ยกเลิกการเชื่อมต่อ repository |
| `action.member.joined` | joined the workspace | เข้าร่วมพื้นที่ทำงาน |
| `action.invitation.created` | created an invitation | สร้างคำเชิญ |
| `action.invitation.revoked` | revoked an invitation | เพิกถอนคำเชิญ |
| `action.branch.created` | created a branch | สร้าง branch |
| `action.branch.pr_opened` | opened a pull request | เปิด pull request |
| `action.branch.merged` | merged a branch | merge branch |
| `action.branch.deleted` | deleted a merged branch | ลบ branch ที่ merge แล้ว |
| `action.workspace.created` | created the workspace | สร้างพื้นที่ทำงาน |
| `action.workspace.archived` | deleted the workspace | ลบพื้นที่ทำงาน |

### Repository

| Key | English | ไทย |
| --- | --- | --- |
| `repo.title.one` | Repository | Repository |
| `repo.title.many` | Repositories | Repository |
| `repo.state.active` | Connected | เชื่อมต่อแล้ว |
| `repo.state.disconnected` | Disconnected | ยกเลิกการเชื่อมต่อแล้ว |
| `repo.reconnect` | Reconnect repository | เชื่อมต่อ repository อีกครั้ง |
| `repo.connect` | Connect repository | เชื่อมต่อ repository |
| `repo.search` | Search repositories | ค้นหา repository |
| `repo.stateGroup` | Repository state | สถานะ repository |
| `repo.all` | All | ทั้งหมด |
| `repo.disconnectLabel` | Disconnect {name} | ยกเลิกการเชื่อมต่อ {name} |
| `repo.disconnect` | Disconnect | ยกเลิกการเชื่อมต่อ |
| `repo.disconnect.title` | Disconnect repository | ยกเลิกการเชื่อมต่อ repository |
| `repo.connect.search` | Search loaded repositories | ค้นหา repository ที่โหลดแล้ว |
| `repo.connectNamed` | Connect {name} | เชื่อมต่อ {name} |
| `repo.connecting` | Connecting… | กำลังเชื่อมต่อ… |
| `repo.connectButton` | Connect | เชื่อมต่อ |

### Branch

| Key | English | ไทย |
| --- | --- | --- |
| `branches.noRepositories` | No connected repositories | ไม่มี repository ที่เชื่อมต่อ |
| `branches.search` | Search branches | ค้นหา branch |
| `branches.loading` | Loading branches… | กำลังโหลด branch… |
| `branches.none` | No branches found | ไม่พบ branch |
| `branches.count.one` | {count} branch | {count} branch |
| `branches.count.many` | {count} branches | {count} branch |
| `branches.default` | Default | ค่าเริ่มต้น |
| `branches.copyName` | Copy branch name | คัดลอกชื่อ branch |
| `branches.copyNamed` | Copy {name} | คัดลอก {name} |
| `branches.openOnGithub` | Open on GitHub | เปิดบน GitHub |
| `branches.openNamedOnGithub` | Open {name} on GitHub | เปิด {name} บน GitHub |
| `branches.tab.github` | On GitHub | บน GitHub |
| `branches.tab.refline` | Created from Refline | สร้างจาก Refline |
| `branches.group.open` | Open | เปิดอยู่ |
| `branches.group.merged` | Merged | Merge แล้ว |
| `branches.group.deleted` | Deleted | ลบแล้ว |
| `branchState.none` | No commits yet | ยังไม่มี commit |
| `branchState.open` | PR #{number} open | PR #{number} เปิดอยู่ |
| `branchState.closed` | PR closed | PR ปิดแล้ว |
| `branchState.merged` | Merged | Merge แล้ว |
| `branchState.failed` | CI failed | CI ไม่ผ่าน |
| `branchState.taskFailed` | Task CI failed | CI ของงานไม่ผ่าน |
| `detail.changes` | Changes | การเปลี่ยนแปลง |
| `detail.files.one` | {count} file | {count} ไฟล์ |
| `detail.files.many` | {count} files | {count} ไฟล์ |
| `steps.pull` | Pull request | Pull request |
| `steps.merged` | Merged into {base} | Merge เข้า {base} แล้ว |
| `steps.next` | Merge into {base} | Merge เข้า {base} |
| `steps.nextStep` | Next step | ขั้นตอนถัดไป |
| `branchStatus.created` | Created | สร้างแล้ว |
| `branchStatus.unknown` | Outcome unknown | ไม่ทราบผลลัพธ์ |
| `branchStatus.deleted` | Deleted | ลบแล้ว |
| `branchOp.meta` | {context} · Base {base} | {context} · Base {base} |
| `branchOp.createdBy` | Created by {name} | สร้างโดย {name} |
| `branchOp.formerMember` | Former member | อดีตสมาชิก |
| `branchOp.check` | Check status | ตรวจสอบสถานะ |
| `branchOp.checking` | Checking… | กำลังตรวจสอบ… |
| `branchOp.copyCommand` | Copy switch command | คัดลอกคำสั่ง switch |
| `branchOp.loading` | Loading branch operations… | กำลังโหลดการสร้าง branch… |
| `pullStatus.open` | Open | เปิดอยู่ |
| `pullStatus.merged` | Merged | Merge แล้ว |
| `pullStatus.closed` | Closed | ปิดแล้ว |
| `branchOp.merge` | Merge | Merge |
| `branchOp.viewChanges` | View changes | ดูการเปลี่ยนแปลง |
| `branchOp.openAgain` | Open new pull request | เปิด pull request ใหม่ |
| `branchOp.openTask` | Open task | เปิดงาน |
| `deleteBranch.title` | Delete branch on GitHub | ลบ branch บน GitHub |
| `deleteBranch.action` | Delete branch | ลบ branch |
| `deleteBranch.deleting` | Deleting… | กำลังลบ… |
| `deleteBranch.lastCommit` | Last commit: | commit ล่าสุด: |
| `restoreBranch.title` | Restore branch on GitHub | กู้คืน branch บน GitHub |
| `restoreBranch.action` | Restore branch | กู้คืน branch |
| `restoreBranch.restoring` | Restoring… | กำลังกู้คืน… |
| `restoreBranch.commit` | Commit: | commit: |
| `branchDlg.statusTitle` | Branch creation status | สถานะการสร้าง branch |
| `branchDlg.create` | Create branch | สร้าง branch |
| `branchDlg.repository` | Repository | Repository |
| `branchDlg.base` | Base branch | Base branch |
| `branchDlg.name` | Branch name | ชื่อ branch |
| `branchDlg.title` | Create a branch for {id} | สร้าง branch สำหรับ {id} |
| `branchDlg.loadingBase` | Loading base branches… | กำลังโหลด base branch… |
| `branchDlg.noBase` | No base branches found. | ไม่พบ base branch |
| `branchDlg.generating` | Generating… | กำลังสร้างชื่อ… |

### Merge และ CI

| Key | English | ไทย |
| --- | --- | --- |
| `merge.title` | Merge into {base} | Merge เข้า {base} |
| `merge.loading` | Loading changes… | กำลังโหลดการเปลี่ยนแปลง… |
| `merge.prTitle` | Pull request title | ชื่อ pull request |
| `merge.open` | Open pull request | เปิด pull request |
| `merge.opening` | Opening… | กำลังเปิด… |
| `merge.conflict` | This branch has conflicts with {base}. | branch นี้มี conflict กับ {base} |
| `merge.viewPullRequest` | View pull request | ดู pull request |
| `merge.method` | Merge method | วิธี merge |
| `merge.method.merge` | Merge commit | Merge commit |
| `merge.method.rebase` | Rebase commits | Rebase commit |
| `merge.confirm` | Merge into {base} | Merge เข้า {base} |
| `merge.merging` | Merging… | กำลัง merge… |
| `merge.merged` | Merged into {base}. | Merge เข้า {base} แล้ว |
| `merge.commits.one` | {count} commit | {count} commit |
| `merge.commits.many` | {count} commits | {count} commit |
| `merge.ci.passed` | CI passed. | CI ผ่านแล้ว |
| `merge.ci.merged` | CI on {base} after the merge | CI ของ {base} หลัง merge |
| `merge.ci.item.failed` | Failed | ไม่ผ่าน |
| `merge.ci.item.passed` | Passed | ผ่าน |
| `merge.approval.thisRepository` | this repository | repository นี้ |
| `merge.approval.open` | Open approval page on GitHub | เปิดหน้าอนุมัติบน GitHub |
| `merge.approval.copy` | Copy link | คัดลอกลิงก์ |
| `merge.error.github_rejected` | GitHub rejected the request. | GitHub ปฏิเสธคำขอนี้ |
| `merge.error.pull_request_exists` | This branch already has an open pull request. | branch นี้มี pull request ที่เปิดอยู่แล้ว |
| `merge.error.merge_conflict` | The branch has conflicts with its base branch. | branch นี้มี conflict กับ base branch |
| `merge.error.branch_has_new_commits` | This branch has commits that were not merged, so it was not deleted. | branch นี้มี commit ที่ยังไม่ได้ merge จึงยังไม่ถูกลบ |

### การแจ้งเตือน

| Key | English | ไทย |
| --- | --- | --- |
| `notify.status.none` | Not connected | ยังไม่ได้เชื่อมต่อ |
| `notify.url` | Incoming webhook URL | Incoming webhook URL |
| `notify.events` | Send a message when | ส่งข้อความเมื่อ |
| `notify.event.ci_failed` | CI fails on a branch with an open pull request | CI ไม่ผ่านบน branch ที่มี pull request เปิดอยู่ |
| `notify.enabled` | Send notifications to this channel | ส่งการแจ้งเตือนไปยังช่องนี้ |
| `notify.test.sending` | Sending… | กำลังส่ง… |
| `notify.remove.title` | Remove {name} | ลบ {name} |
