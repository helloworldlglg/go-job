package executor

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type GlueRuntime struct {
	GlueType string
	Command  string
	Args     []string
	Suffix   string
	Script   bool
}

type GlueGroovyInvocation struct {
	JobID          int64
	LogID          int64
	LogDateTime    int64
	LogFileName    string
	GlueUpdatetime int64
	GlueSource     string
	ExecutorParams string
	BroadcastIndex int
	BroadcastTotal int
}

const glueGroovyResultPrefix = "__GO_JOB_GLUE_GROOVY_RESULT__\t"

func IsGlueScript(glueType string) bool {
	runtime, ok := GlueRuntimeSpec(glueType)
	return ok && runtime.Script
}

func IsGlueGroovy(glueType string) bool {
	return strings.EqualFold(strings.TrimSpace(glueType), "GLUE_GROOVY")
}

func GlueRuntimeSpec(glueType string) (GlueRuntime, bool) {
	switch strings.ToUpper(strings.TrimSpace(glueType)) {
	case "GLUE_GROOVY":
		return GlueRuntime{GlueType: "GLUE_GROOVY", Command: "groovy"}, true
	case "GLUE_SHELL":
		return GlueRuntime{GlueType: "GLUE_SHELL", Command: "bash", Suffix: ".sh", Script: true}, true
	case "GLUE_PYTHON":
		return GlueRuntime{GlueType: "GLUE_PYTHON", Command: "python3", Suffix: ".py", Script: true}, true
	case "GLUE_PYTHON2":
		return GlueRuntime{GlueType: "GLUE_PYTHON2", Command: "python", Suffix: ".py", Script: true}, true
	case "GLUE_NODEJS":
		return GlueRuntime{GlueType: "GLUE_NODEJS", Command: "node", Suffix: ".js", Script: true}, true
	case "GLUE_PHP":
		return GlueRuntime{GlueType: "GLUE_PHP", Command: "php", Suffix: ".php", Script: true}, true
	case "GLUE_POWERSHELL":
		return GlueRuntime{GlueType: "GLUE_POWERSHELL", Command: "powershell", Suffix: ".ps1", Script: true}, true
	default:
		return GlueRuntime{}, false
	}
}

func CommandForGlueGroovyHandler(ctx context.Context, logDir string, invocation GlueGroovyInvocation, lookPath func(string) (string, error)) (*exec.Cmd, func(), error) {
	runtime, _ := GlueRuntimeSpec("GLUE_GROOVY")
	commandPath, err := lookPath(runtime.Command)
	if err != nil {
		return nil, nil, err
	}
	baseDir := GlueGroovyWorkDir(logDir)
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, nil, err
	}
	workDir, err := os.MkdirTemp(baseDir, fmt.Sprintf("%d_%d_", invocation.JobID, invocation.GlueUpdatetime))
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		_ = os.RemoveAll(workDir)
	}
	sourceFile := filepath.Join(workDir, "source.groovy")
	if err := os.WriteFile(sourceFile, []byte(invocation.GlueSource), 0o644); err != nil {
		cleanup()
		return nil, nil, err
	}
	runnerFile := filepath.Join(workDir, "runner.groovy")
	if err := os.WriteFile(runnerFile, []byte(glueGroovyRunnerSource), 0o644); err != nil {
		cleanup()
		return nil, nil, err
	}
	args := []string{
		runnerFile,
		sourceFile,
		strconv.FormatInt(invocation.JobID, 10),
		strconv.FormatInt(invocation.LogID, 10),
		strconv.FormatInt(invocation.LogDateTime, 10),
		invocation.LogFileName,
		invocation.ExecutorParams,
		strconv.Itoa(invocation.BroadcastIndex),
		strconv.Itoa(invocation.BroadcastTotal),
		strconv.FormatInt(invocation.GlueUpdatetime, 10),
		glueGroovyResultPrefix,
	}
	return commandContext(ctx, commandPath, args...), cleanup, nil
}

func GlueGroovyWorkDir(logDir string) string {
	return filepath.Join(GlueSourceDir(logDir), "groovy")
}

func ParseGlueGroovyResult(output string) (string, int, string, bool) {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	resultIndex := -1
	for i, line := range lines {
		if strings.HasPrefix(line, glueGroovyResultPrefix) {
			resultIndex = i
		}
	}
	if resultIndex < 0 {
		return strings.TrimSpace(output), 0, "", false
	}
	payload := strings.TrimPrefix(lines[resultIndex], glueGroovyResultPrefix)
	parts := strings.SplitN(payload, "\t", 2)
	if len(parts) != 2 {
		return strings.TrimSpace(strings.Join(append(lines[:resultIndex], lines[resultIndex+1:]...), "\n")), 0, "", false
	}
	code, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return strings.TrimSpace(strings.Join(append(lines[:resultIndex], lines[resultIndex+1:]...), "\n")), 0, "", false
	}
	msgBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(parts[1]))
	if err != nil {
		return strings.TrimSpace(strings.Join(append(lines[:resultIndex], lines[resultIndex+1:]...), "\n")), 0, "", false
	}
	logLines := make([]string, 0, len(lines)-1)
	logLines = append(logLines, lines[:resultIndex]...)
	logLines = append(logLines, lines[resultIndex+1:]...)
	return strings.TrimSpace(strings.Join(logLines, "\n")), code, string(msgBytes), true
}

func CommandForGlueRuntime(ctx context.Context, runtime GlueRuntime, lookPath func(string) (string, error)) (*exec.Cmd, error) {
	commandPath, err := lookPath(runtime.Command)
	if err != nil {
		return nil, err
	}
	return commandContext(ctx, commandPath, runtime.Args...), nil
}

func CommandForGlueScriptFile(ctx context.Context, runtime GlueRuntime, scriptFile string, scriptParams []string, lookPath func(string) (string, error)) (*exec.Cmd, error) {
	if !runtime.Script {
		return CommandForGlueRuntime(ctx, runtime, lookPath)
	}
	commandPath, err := lookPath(runtime.Command)
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, len(runtime.Args)+1+len(scriptParams))
	args = append(args, runtime.Args...)
	args = append(args, scriptFile)
	args = append(args, scriptParams...)
	return commandContext(ctx, commandPath, args...), nil
}

func commandContext(ctx context.Context, commandPath string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, commandPath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 100 * time.Millisecond
	return cmd
}

func GlueSourceDir(logDir string) string {
	trimmed := strings.TrimSpace(logDir)
	if trimmed == "" {
		trimmed = filepath.Join(os.TempDir(), "go-job-executor", "jobhandler")
	}
	return filepath.Join(trimmed, "gluesource")
}

func GlueScriptFilePath(logDir string, jobID int64, glueUpdatetime int64, glueType string) (string, bool) {
	runtime, ok := GlueRuntimeSpec(glueType)
	if !ok || !runtime.Script || strings.TrimSpace(runtime.Suffix) == "" || jobID <= 0 {
		return "", false
	}
	if glueUpdatetime <= 0 {
		glueUpdatetime = time.Now().UnixMilli()
	}
	fileName := fmt.Sprintf("%d_%d%s", jobID, glueUpdatetime, runtime.Suffix)
	return filepath.Join(GlueSourceDir(logDir), fileName), true
}

func WriteGlueScriptFile(logDir string, jobID int64, glueUpdatetime int64, glueType string, source string) (string, error) {
	scriptFile, ok := GlueScriptFilePath(logDir, jobID, glueUpdatetime, glueType)
	if !ok {
		return "", fmt.Errorf("glueType[%s] or jobId[%d] is not valid for script file", glueType, jobID)
	}
	dir := filepath.Dir(scriptFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	prefix := fmt.Sprintf("%d_", jobID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		oldPath := filepath.Join(dir, entry.Name())
		if oldPath != scriptFile {
			_ = os.Remove(oldPath)
		}
	}
	if _, err := os.Stat(scriptFile); err == nil {
		return scriptFile, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.WriteFile(scriptFile, []byte(source), 0o755); err != nil {
		return "", err
	}
	return scriptFile, nil
}

const glueGroovyRunnerSource = `
import java.util.regex.Matcher

def sourceFile = args[0]
def jobId = args[1] as long
def logId = args[2] as long
def logDateTime = args[3] as long
def logFileName = args[4]
def jobParam = args[5]
def shardIndex = args[6] as int
def shardTotal = args[7] as int
def glueUpdatetime = args[8] as long
def sentinel = args[9]

def gcl = new GroovyClassLoader(this.class.classLoader)
gcl.parseClass('''
package com.xxl.job.core.handler

abstract class IJobHandler {
    void init() throws Exception {}
    abstract void execute() throws Exception
    void destroy() throws Exception {}
}
''')
gcl.parseClass('''
package com.xxl.job.core.context

import java.io.PrintWriter
import java.io.StringWriter
import java.util.regex.Matcher

class XxlJobContext {
    static final int HANDLE_CODE_SUCCESS = 200
    static final int HANDLE_CODE_FAIL = 500
    static final int HANDLE_CODE_TIMEOUT = 502
    private static final InheritableThreadLocal<XxlJobContext> contextHolder = new InheritableThreadLocal<XxlJobContext>()

    final long jobId
    final String jobParam
    final long logId
    final long logDateTime
    final String logFileName
    final int shardIndex
    final int shardTotal
    int handleCode = HANDLE_CODE_SUCCESS
    String handleMsg

    XxlJobContext(long jobId, String jobParam, long logId, long logDateTime, String logFileName, int shardIndex, int shardTotal) {
        this.jobId = jobId
        this.jobParam = jobParam
        this.logId = logId
        this.logDateTime = logDateTime
        this.logFileName = logFileName
        this.shardIndex = shardIndex
        this.shardTotal = shardTotal
    }

    XxlJobContext(long jobId, String jobParam, String jobLogFileName, int shardIndex, int shardTotal) {
        this(jobId, jobParam, -1L, -1L, jobLogFileName, shardIndex, shardTotal)
    }

    static void setXxlJobContext(XxlJobContext context) { contextHolder.set(context) }
    static XxlJobContext getXxlJobContext() { contextHolder.get() }
    long getJobId() { jobId }
    String getJobParam() { jobParam }
    long getLogId() { logId }
    long getLogDateTime() { logDateTime }
    String getLogFileName() { logFileName }
    String getJobLogFileName() { logFileName }
    int getShardIndex() { shardIndex }
    int getShardTotal() { shardTotal }
    int getHandleCode() { handleCode }
    void setHandleCode(int handleCode) { this.handleCode = handleCode }
    String getHandleMsg() { handleMsg }
    void setHandleMsg(String handleMsg) { this.handleMsg = handleMsg }
}

class XxlJobHelper {
    static long getJobId() {
        def context = XxlJobContext.getXxlJobContext()
        context == null ? -1L : context.jobId
    }
    static String getJobParam() { XxlJobContext.getXxlJobContext()?.jobParam }
    static long getLogId() {
        def context = XxlJobContext.getXxlJobContext()
        context == null ? -1L : context.logId
    }
    static long getLogDateTime() {
        def context = XxlJobContext.getXxlJobContext()
        context == null ? -1L : context.logDateTime
    }
    static String getLogFileName() { XxlJobContext.getXxlJobContext()?.logFileName }
    static String getJobLogFileName() { getLogFileName() }
    static int getShardIndex() {
        def context = XxlJobContext.getXxlJobContext()
        context == null ? -1 : context.shardIndex
    }
    static int getShardTotal() {
        def context = XxlJobContext.getXxlJobContext()
        context == null ? -1 : context.shardTotal
    }

    static boolean log(String pattern, Object... appendLogArguments) {
        String appendLog = pattern == null ? "" : pattern
        appendLogArguments?.each { arg ->
            appendLog = appendLog.replaceFirst("\\{\\}", Matcher.quoteReplacement(String.valueOf(arg)))
        }
        println appendLog
        true
    }

    static boolean log(Throwable throwable) {
        if (throwable == null) {
            return false
        }
        def sw = new StringWriter()
        throwable.printStackTrace(new PrintWriter(sw))
        println sw.toString()
        true
    }

    static boolean handleSuccess() { handleResult(XxlJobContext.HANDLE_CODE_SUCCESS, null) }
    static boolean handleSuccess(String handleMsg) { handleResult(XxlJobContext.HANDLE_CODE_SUCCESS, handleMsg) }
    static boolean handleFail() { handleResult(XxlJobContext.HANDLE_CODE_FAIL, null) }
    static boolean handleFail(String handleMsg) { handleResult(XxlJobContext.HANDLE_CODE_FAIL, handleMsg) }
    static boolean handleTimeout() { handleResult(XxlJobContext.HANDLE_CODE_TIMEOUT, null) }
    static boolean handleTimeout(String handleMsg) { handleResult(XxlJobContext.HANDLE_CODE_TIMEOUT, handleMsg) }

    static boolean handleResult(int handleCode, String handleMsg) {
        def context = XxlJobContext.getXxlJobContext()
        if (context == null) {
            return false
        }
        context.handleCode = handleCode
        if (handleMsg != null) {
            context.handleMsg = handleMsg
        }
        true
    }
}
''')

def contextClass = gcl.loadClass('com.xxl.job.core.context.XxlJobContext')
def helperClass = gcl.loadClass('com.xxl.job.core.context.XxlJobHelper')
def handlerClass = gcl.loadClass('com.xxl.job.core.handler.IJobHandler')
def xxlJobContext = contextClass
    .getConstructor(Long.TYPE, String, Long.TYPE, Long.TYPE, String, Integer.TYPE, Integer.TYPE)
    .newInstance(jobId, jobParam, logId, logDateTime, logFileName, shardIndex, shardTotal)
contextClass.setXxlJobContext(xxlJobContext)

def emitResult = { int code, String msg ->
    def encoded = (msg == null ? '' : msg).getBytes('UTF-8').encodeBase64().toString()
    println "${sentinel}${code}\t${encoded}"
}

try {
    def source = new File(sourceFile).getText('UTF-8')
    def clazz = gcl.parseClass(source)
    def instance = clazz.newInstance()
    if (!handlerClass.isInstance(instance)) {
        throw new IllegalArgumentException('>>>>>>>>>>> xxl-glue, loadNewInstance error, cannot convert from instance[' + instance.getClass() + '] to IJobHandler')
    }
    try {
        instance.init()
    } catch (Throwable initThrowable) {
        initThrowable.printStackTrace(System.out)
    }
    try {
        helperClass.log("----------- glue.version:{} -----------", glueUpdatetime)
        instance.execute()
    } finally {
        try {
            instance.destroy()
        } catch (Throwable destroyThrowable) {
            destroyThrowable.printStackTrace(System.out)
        }
    }
    def code = xxlJobContext.getHandleCode()
    def msg = xxlJobContext.getHandleMsg()
    emitResult(code, msg)
} catch (Throwable throwable) {
    def sw = new StringWriter()
    throwable.printStackTrace(new PrintWriter(sw))
    def errorMsg = sw.toString()
    print errorMsg
    emitResult(500, errorMsg)
}
`
