package service

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/buserr"
	"github.com/1Panel-dev/1Panel/core/custom/release"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/common"
	"github.com/1Panel-dev/1Panel/core/utils/controller"
	"github.com/1Panel-dev/1Panel/core/utils/ctl_conf"
	"github.com/1Panel-dev/1Panel/core/utils/files"
	"github.com/1Panel-dev/1Panel/core/utils/req_helper"
	upgradeUtil "github.com/1Panel-dev/1Panel/core/utils/upgrade"
	"github.com/1Panel-dev/1Panel/core/utils/xpack"
)

type serviceInfo struct {
	basePath     string
	coreName     string
	agentName    string
	selCoreName  string
	selAgentName string
}

const minUpgradeFreeSpace = 500 << 20 // 500MB

func loadServiceInfo() (serviceInfo, error) {
	basePath, err := controller.GetServicePath("")
	if err != nil {
		global.LOG.Errorf("get service path failed: %v", err)
		return serviceInfo{}, err
	}
	coreName, err := controller.LoadServiceName("1panel-core")
	if err != nil {
		global.LOG.Errorf("load core service name failed: %v", err)
		return serviceInfo{}, err
	}
	agentName, err := controller.LoadServiceName("1panel-agent")
	if err != nil {
		global.LOG.Errorf("load agent service name failed: %v", err)
		return serviceInfo{}, err
	}
	selCoreName, err := controller.SelectInitScript("1panel-core")
	if err != nil {
		global.LOG.Errorf("select core init script failed: %v", err)
		return serviceInfo{}, err
	}
	selAgentName, err := controller.SelectInitScript("1panel-agent")
	if err != nil {
		global.LOG.Errorf("select agent init script failed: %v", err)
		return serviceInfo{}, err
	}
	return serviceInfo{
		basePath:     basePath,
		coreName:     coreName,
		agentName:    agentName,
		selCoreName:  selCoreName,
		selAgentName: selAgentName,
	}, nil
}

type UpgradeService struct{}

type IUpgradeService interface {
	Upgrade(req dto.Upgrade) error
	Rollback(req dto.OperateByID) error
	LoadNotes(req dto.Upgrade) (string, error)
	SearchUpgrade() (*dto.UpgradeInfo, error)
	LoadRelease() ([]dto.ReleasesNotes, error)
}

func NewIUpgradeService() IUpgradeService {
	return &UpgradeService{}
}

func fetchRelease(url string) ([]byte, error) {
	status, body, err := req_helper.HandleRequestWithProxy(url, http.MethodGet, 12)
	if err != nil {
		return nil, fmt.Errorf("check jklolixxs/1Panel release: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("check jklolixxs/1Panel release: HTTP %d", status)
	}
	return body, nil
}

func availableUpgrade() (release.Package, error) {
	if global.CONF.Base.IsOffline {
		return release.Package{}, nil
	}
	installed, err := settingRepo.GetValueByKey("SystemVersion")
	if err != nil {
		return release.Package{}, err
	}
	arch, err := common.LoadArch()
	if err != nil {
		return release.Package{}, err
	}
	pkg, err := release.Latest(fetchRelease, arch)
	if err != nil {
		return release.Package{}, err
	}
	newer, err := release.Newer(pkg.Tag, installed)
	if err != nil || !newer {
		return release.Package{}, err
	}
	return pkg, nil
}

func (u *UpgradeService) SearchUpgrade() (*dto.UpgradeInfo, error) {
	pkg, err := availableUpgrade()
	if err != nil {
		return nil, err
	}
	if pkg.Tag == "" {
		return &dto.UpgradeInfo{}, nil
	}
	notes, err := release.Notes(fetchRelease, pkg.Tag)
	if err != nil {
		return nil, err
	}
	return &dto.UpgradeInfo{LatestVersion: pkg.Tag, ReleaseNote: notes}, nil
}

func (u *UpgradeService) LoadNotes(req dto.Upgrade) (string, error) {
	return release.Notes(fetchRelease, req.Version)
}

var upgradeMu sync.Mutex

func (u *UpgradeService) Upgrade(req dto.Upgrade) error {
	// Recheck the signed release on confirmation. Never use a client-supplied
	// version to select a download URL or create an upgrade directory.
	pkg, err := availableUpgrade()
	if err != nil {
		return err
	}
	if pkg.Tag == "" || pkg.Tag != req.Version {
		return fmt.Errorf("release unavailable, please check jklolixxs/1Panel again")
	}
	svcInfo, err := loadServiceInfo()
	if err != nil {
		return err
	}
	if err := checkUpgradeSpace(); err != nil {
		return err
	}

	if !upgradeMu.TryLock() {
		return fmt.Errorf("upgrade already in progress")
	}
	baseDir := path.Join(global.CONF.Base.InstallDir, "1panel/tmp/upgrade", pkg.Tag)
	originalDir := path.Join(baseDir, "original")
	downloadDir, err := os.MkdirTemp(path.Join(global.CONF.Base.InstallDir, "1panel"), ".upgrade-")
	if err != nil {
		upgradeMu.Unlock()
		return err
	}
	if err := settingRepo.Update("SystemStatus", "Upgrading"); err != nil {
		_ = os.RemoveAll(downloadDir)
		upgradeMu.Unlock()
		return err
	}
	go func() {
		defer upgradeMu.Unlock()
		defer os.RemoveAll(downloadDir)
		archive := path.Join(downloadDir, pkg.Filename)
		if err := files.DownloadFileWithProxyStream(pkg.URL(), archive); err != nil {
			global.LOG.Errorf("download %s failed: %v", pkg.Tag, err)
			_ = settingRepo.Update("SystemStatus", "Free")
			return
		}
		if err := pkg.VerifyFile(archive); err != nil {
			global.LOG.Errorf("verify %s failed: %v", pkg.Tag, err)
			_ = settingRepo.Update("SystemStatus", "Free")
			return
		}
		if err := files.HandleUnTar(archive, downloadDir, ""); err != nil {
			global.LOG.Errorf("decompress file failed, err: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			return
		}
		tmpDir := path.Join(downloadDir, strings.TrimSuffix(pkg.Filename, ".tar.gz"))
		// 1pctl is read again by both Core and Agent at startup.
		control := path.Join(tmpDir, "1pctl")
		if err := ctl_conf.PrepareUpgrade("/usr/local/bin/1pctl", control, pkg.Tag); err != nil {
			global.LOG.Errorf("prepare 1pctl failed: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			return
		}
		if err := os.MkdirAll(originalDir, 0700); err != nil {
			global.LOG.Errorf("create backup directory failed: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			return
		}
		if err := u.handleBackup(originalDir, svcInfo); err != nil {
			global.LOG.Errorf("handle backup original file failed, err: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			return
		}
		itemLog := model.UpgradeLog{NodeID: 0, OldVersion: global.CONF.Base.Version, NewVersion: pkg.Tag, BackupFile: baseDir}
		_ = upgradeLogRepo.Create(&itemLog)

		global.LOG.Info("backup original data successful, now start to upgrade!")

		if err := files.CopyFileWithRename(path.Join(tmpDir, "1panel-core"), "/usr/local/bin/1panel-core"); err != nil {
			global.LOG.Errorf("upgrade 1panel-core failed, err: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			u.handleRollback(originalDir, 1, svcInfo)
			return
		}
		if err := files.CopyFileWithRename(path.Join(tmpDir, "1panel-agent"), "/usr/local/bin/1panel-agent"); err != nil {
			global.LOG.Errorf("upgrade 1panel-agent failed, err: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			u.handleRollback(originalDir, 1, svcInfo)
			return
		}

		if err := files.CopyFileWithRename(path.Join(tmpDir, "1pctl"), "/usr/local/bin/1pctl"); err != nil {
			global.LOG.Errorf("upgrade 1pctl failed, err: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			u.handleRollback(originalDir, 2, svcInfo)
			return
		}
		initScriptPath := path.Join(tmpDir, "initscript")

		if err := files.CopyItem(false, true, path.Join(initScriptPath, svcInfo.selCoreName), svcInfo.basePath); err != nil {
			global.LOG.Errorf("upgrade %s failed, err: %v", svcInfo.coreName, err)
			_ = settingRepo.Update("SystemStatus", "Free")
			u.handleRollback(originalDir, 3, svcInfo)
			return
		}
		if err := files.CopyItem(false, true, path.Join(initScriptPath, svcInfo.selAgentName), svcInfo.basePath); err != nil {
			global.LOG.Errorf("upgrade %s failed, err: %v", svcInfo.agentName, err)
			_ = settingRepo.Update("SystemStatus", "Free")
			u.handleRollback(originalDir, 3, svcInfo)
			return
		}

		if err := files.CopyItem(true, true, path.Join(tmpDir, "lang"), "/usr/local/bin"); err != nil {
			global.LOG.Errorf("Update language files failed: %v", err)
			_ = settingRepo.Update("SystemStatus", "Free")
			u.handleRollback(originalDir, 4, svcInfo)
			return
		}
		// Fork packages do not ship GeoIP.mmdb. Preserve the local database.
		_ = os.RemoveAll(downloadDir) // Restarting Core can prevent deferred cleanup.
		global.LOG.Info("upgrade successful!")
		dropBackupCopies()
		xpack.MultiNodeProvider.AutoUpgradeWithMaster()
		_ = settingRepo.Update("SystemVersion", pkg.Tag)
		_ = global.AgentDB.Model(&model.Setting{}).Where("key = ?", "SystemVersion").Updates(map[string]interface{}{"value": pkg.Tag}).Error
		global.CONF.Base.Version = pkg.Tag
		_ = settingRepo.Update("SystemStatus", "Free")

		controller.RestartPanel(true, true, true)
	}()
	return nil
}

func (u *UpgradeService) Rollback(req dto.OperateByID) error {
	log, _ := upgradeLogRepo.Get(repo.WithByID(req.ID))
	if log.ID == 0 {
		return buserr.New("ErrRecordNotFound")
	}
	svcInfo, err := loadServiceInfo()
	if err != nil {
		return err
	}
	u.handleRollback(log.BackupFile, 3, svcInfo)
	return nil
}

func (u *UpgradeService) LoadRelease() ([]dto.ReleasesNotes, error) {
	list, err := release.History(fetchRelease)
	if err != nil {
		return nil, err
	}
	notes := make([]dto.ReleasesNotes, 0, len(list))
	for _, item := range list {
		notes = append(notes, dto.ReleasesNotes{
			Version: item.Tag, CreatedAt: item.PublishedAt.Format("2006-01-02"), Content: item.Notes(),
		})
	}
	return notes, nil
}

func checkUpgradeSpace() error {
	dir := global.CONF.Base.InstallDir
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return err
	}
	avail := stat.Bavail * uint64(stat.Bsize)
	if avail < minUpgradeFreeSpace {
		return fmt.Errorf("available space of %s is %d MB, less than required 500MB", dir, avail>>20)
	}
	return nil
}

func (u *UpgradeService) handleBackup(originalDir string, svcInfo serviceInfo) error {
	if err := files.CopyItem(false, true, "/usr/local/bin/1panel-core", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, "/usr/local/bin/1panel-agent", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, "/usr/local/bin/1pctl", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(true, true, "/usr/local/bin/lang", originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, path.Join(svcInfo.basePath, svcInfo.coreName), originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(false, true, path.Join(svcInfo.basePath, svcInfo.agentName), originalDir); err != nil {
		return err
	}
	if err := files.CopyItem(true, true, path.Join(global.CONF.Base.InstallDir, "1panel/db"), originalDir); err != nil {
		return err
	}
	return nil
}

func (u *UpgradeService) handleRollback(originalDir string, errStep int, svcInfo serviceInfo) {
	_ = settingRepo.Update("SystemStatus", "Free")
	dbPath := path.Join(global.CONF.Base.InstallDir, "1panel")
	if _, err := os.Stat(path.Join(originalDir, "db")); err == nil {
		if err := os.Chmod(path.Join(originalDir, "db"), 0700); err != nil {
			global.LOG.Errorf("set rollback db dir permissions failed, err: %v", err)
		} else if err := files.CopyItem(true, true, path.Join(originalDir, "db"), dbPath); err != nil {
			global.LOG.Errorf("rollback 1panel db failed, err: %v", err)
		}
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "1panel-core"), "/usr/local/bin/1panel-core"); err != nil {
		global.LOG.Errorf("rollback 1panel-core failed, err: %v", err)
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "1panel-agent"), "/usr/local/bin/1panel-agent"); err != nil {
		global.LOG.Errorf("rollback 1panel-agent failed, err: %v", err)
	}
	if errStep == 1 {
		return
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, "1pctl"), "/usr/local/bin/1pctl"); err != nil {
		global.LOG.Errorf("rollback 1pctl failed, err: %v", err)
	}
	if errStep == 2 {
		return
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, svcInfo.coreName), path.Join(svcInfo.basePath, svcInfo.coreName)); err != nil {
		global.LOG.Errorf("rollback %s failed, err: %v", svcInfo.coreName, err)
	}
	if err := files.CopyFileWithRename(path.Join(originalDir, svcInfo.agentName), path.Join(svcInfo.basePath, svcInfo.agentName)); err != nil {
		global.LOG.Errorf("rollback %s failed, err: %v", svcInfo.agentName, err)
	}
	if errStep == 3 {
		return
	}
	if err := files.CopyItem(true, true, path.Join(originalDir, "lang"), "/usr/local/bin"); err != nil {
		global.LOG.Errorf("rollback language files failed, err: %v", err)
	}
}

func dropBackupCopies() {
	backupCopies, _ := settingRepo.GetValueByKey("UpgradeBackupCopies")
	if err := upgradeUtil.DropBackupCopies(global.CONF.Base.InstallDir, backupCopies); err != nil {
		global.LOG.Errorf("read upgrade dir failed, err: %v", err)
	}
}
