//go:build mage
// +build mage

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	appName    = "crawler-scheduler"
	modulePath = "github.com/crawler-scheduler/crawler-scheduler"
)

// Platform 目标平台
type Platform struct {
	OS   string
	Arch string
}

// Build 构建当前平台的二进制文件
func Build() error {
	fmt.Println("开始构建...")

	outputDir := "dist"
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}

	version := getVersion()
	buildTime := time.Now().Format(time.RFC3339)
	gitCommit := getGitCommit()

	ldflags := fmt.Sprintf(
		`-s -w -X "%s/internal/version.Version=%s" -X "%s/internal/version.BuildTime=%s" -X "%s/internal/version.GitCommit=%s"`,
		modulePath, version,
		modulePath, buildTime,
		modulePath, gitCommit,
	)

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	outputFile := filepath.Join(outputDir, fmt.Sprintf("%s-%s-%s%s", appName, runtime.GOOS, runtime.GOARCH, ext))

	cmd := exec.Command("go", "build",
		"-ldflags", ldflags,
		"-o", outputFile,
		".",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	fmt.Printf("构建: %s\n", outputFile)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("构建失败: %w", err)
	}

	fmt.Println("构建完成!")
	return nil
}

// BuildAll 构建所有平台的二进制文件
func BuildAll() error {
	fmt.Println("开始构建所有平台...")

	outputDir := "dist"
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}

	version := getVersion()
	buildTime := time.Now().Format(time.RFC3339)
	gitCommit := getGitCommit()

	ldflags := fmt.Sprintf(
		`-s -w -X "%s/internal/version.Version=%s" -X "%s/internal/version.BuildTime=%s" -X "%s/internal/version.GitCommit=%s"`,
		modulePath, version,
		modulePath, buildTime,
		modulePath, gitCommit,
	)

	platforms := []Platform{
		{OS: "linux", Arch: "amd64"},
		{OS: "linux", Arch: "arm64"},
		{OS: "windows", Arch: "amd64"},
		{OS: "windows", Arch: "arm64"},
		{OS: "darwin", Arch: "amd64"},
		{OS: "darwin", Arch: "arm64"},
	}

	for _, platform := range platforms {
		ext := ""
		if platform.OS == "windows" {
			ext = ".exe"
		}

		outputFile := filepath.Join(outputDir, fmt.Sprintf("%s-%s-%s%s", appName, platform.OS, platform.Arch, ext))

		cmd := exec.Command("go", "build",
			"-ldflags", ldflags,
			"-o", outputFile,
			".",
		)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(),
			"CGO_ENABLED=0",
			fmt.Sprintf("GOOS=%s", platform.OS),
			fmt.Sprintf("GOARCH=%s", platform.Arch),
		)

		fmt.Printf("构建: %s (%s/%s)\n", outputFile, platform.OS, platform.Arch)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("构建 %s/%s 失败: %w", platform.OS, platform.Arch, err)
		}
	}

	fmt.Println("所有平台构建完成!")
	return nil
}

// BuildLinux 构建 Linux 二进制文件
func BuildLinux() error {
	return buildPlatform("linux", "amd64")
}

// BuildLinuxArm64 构建 Linux ARM64 二进制文件
func BuildLinuxArm64() error {
	return buildPlatform("linux", "arm64")
}

// BuildWindows 构建 Windows 二进制文件
func BuildWindows() error {
	return buildPlatform("windows", "amd64")
}

// BuildWindowsArm64 构建 Windows ARM64 二进制文件
func BuildWindowsArm64() error {
	return buildPlatform("windows", "arm64")
}

// BuildMacOS 构建 macOS 二进制文件
func BuildMacOS() error {
	return buildPlatform("darwin", "amd64")
}

// BuildMacOSArm64 构建 macOS ARM64 二进制文件
func BuildMacOSArm64() error {
	return buildPlatform("darwin", "arm64")
}

func buildPlatform(os, arch string) error {
	outputDir := "dist"
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}

	version := getVersion()
	buildTime := time.Now().Format(time.RFC3339)
	gitCommit := getGitCommit()

	ldflags := fmt.Sprintf(
		`-s -w -X "%s/internal/version.Version=%s" -X "%s/internal/version.BuildTime=%s" -X "%s/internal/version.GitCommit=%s"`,
		modulePath, version,
		modulePath, buildTime,
		modulePath, gitCommit,
	)

	ext := ""
	if os == "windows" {
		ext = ".exe"
	}

	outputFile := filepath.Join(outputDir, fmt.Sprintf("%s-%s-%s%s", appName, os, arch, ext))

	cmd := exec.Command("go", "build",
		"-ldflags", ldflags,
		"-o", outputFile,
		".",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		fmt.Sprintf("GOOS=%s", os),
		fmt.Sprintf("GOARCH=%s", arch),
	)

	fmt.Printf("构建: %s (%s/%s)\n", outputFile, os, arch)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("构建失败: %w", err)
	}

	fmt.Println("构建完成!")
	return nil
}

// Run 运行应用
func Run() error {
	fmt.Println("启动应用...")
	cmd := exec.Command("go", "run", ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return cmd.Run()
}

// Test 运行测试
func Test() error {
	fmt.Println("运行测试...")
	cmd := exec.Command("go", "test", "-v", "./...")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return cmd.Run()
}

// TestCoverage 运行测试并生成覆盖率报告
func TestCoverage() error {
	fmt.Println("运行测试覆盖率...")
	cmd := exec.Command("go", "test", "-coverprofile=coverage.out", "./...")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		return err
	}

	htmlCmd := exec.Command("go", "tool", "cover", "-html=coverage.out", "-o", "coverage.html")
	htmlCmd.Stdout = os.Stdout
	htmlCmd.Stderr = os.Stderr
	return htmlCmd.Run()
}

// Clean 清理构建产物
func Clean() error {
	fmt.Println("清理构建产物...")

	dirs := []string{"dist", "coverage.out", "coverage.html"}
	for _, dir := range dirs {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("清理 %s 失败: %w", dir, err)
		}
	}

	fmt.Println("清理完成!")
	return nil
}

// Lint 运行代码检查
func Lint() error {
	fmt.Println("运行代码检查...")

	_, err := exec.LookPath("golangci-lint")
	if err != nil {
		fmt.Println("警告: golangci-lint 未安装，跳过代码检查")
		fmt.Println("安装命令: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest")
		return nil
	}

	cmd := exec.Command("golangci-lint", "run", "./...")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return cmd.Run()
}

// Vet 运行 go vet
func Vet() error {
	fmt.Println("运行 go vet...")
	cmd := exec.Command("go", "vet", "./...")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return cmd.Run()
}

// Fmt 格式化代码
func Fmt() error {
	fmt.Println("格式化代码...")
	cmd := exec.Command("gofmt", "-s", "-w", ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return cmd.Run()
}

// Tidy 整理依赖
func Tidy() error {
	fmt.Println("整理依赖...")
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return cmd.Run()
}

// InitSQL 初始化数据库
func InitSQL() error {
	sqlFile := "sql/init.sql"
	if _, err := os.Stat(sqlFile); os.IsNotExist(err) {
		return fmt.Errorf("SQL文件不存在: %s", sqlFile)
	}

	fmt.Printf("SQL初始化脚本位置: %s\n", sqlFile)
	fmt.Println("请使用以下命令手动导入数据库:")
	fmt.Printf("  mysql -u root -p < %s\n", sqlFile)
	return nil
}

// Version 显示版本信息
func Version() error {
	fmt.Printf("应用名称: %s\n", appName)
	fmt.Printf("版本: %s\n", getVersion())
	fmt.Printf("Go版本: %s\n", runtime.Version())
	fmt.Printf("平台: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	return nil
}

// Help 显示帮助信息
func Help() {
	fmt.Println("可用命令:")
	fmt.Println("  mage build            - 构建当前平台的二进制文件")
	fmt.Println("  mage buildAll         - 构建所有平台的二进制文件")
	fmt.Println("  mage buildLinux       - 构建 Linux AMD64 二进制文件")
	fmt.Println("  mage buildLinuxArm64  - 构建 Linux ARM64 二进制文件")
	fmt.Println("  mage buildWindows     - 构建 Windows AMD64 二进制文件")
	fmt.Println("  mage buildMacOS       - 构建 macOS AMD64 二进制文件")
	fmt.Println("  mage buildMacOSArm64  - 构建 macOS ARM64 二进制文件")
	fmt.Println("  mage run              - 运行应用")
	fmt.Println("  mage test             - 运行测试")
	fmt.Println("  mage testCoverage     - 运行测试并生成覆盖率报告")
	fmt.Println("  mage clean            - 清理构建产物")
	fmt.Println("  mage lint             - 运行代码检查")
	fmt.Println("  mage vet              - 运行 go vet")
	fmt.Println("  mage fmt              - 格式化代码")
	fmt.Println("  mage tidy             - 整理依赖")
	fmt.Println("  mage initSQL          - 显示数据库初始化说明")
	fmt.Println("  mage version          - 显示版本信息")
	fmt.Println("  mage help             - 显示帮助信息")
}

func getVersion() string {
	if v := os.Getenv("APP_VERSION"); v != "" {
		return v
	}
	return "1.0.0"
}

func getGitCommit() string {
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(output))
}
