# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
BLUE='\033[0;34m'
PURPLE='\033[0;35m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Logging functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# 在发布前验证真正的可刷写产物，而不是把 kernel.bin 或空目录当作成功。
# 返回非零会由 build.sh 的 set -e 直接终止构建。
verify_firmware_artifacts() {
    local dev="$1"
    local firmware_dir="$2"
    local image_count=0
    local expected_images=1
    local manifest_count=0
    local arthur_count=0
    local athena_count=0

    if [[ ! -d "$firmware_dir" ]]; then
        log_error "固件目录不存在: $firmware_dir"
        return 1
    fi

    case "$dev" in
        x64_immwrt|dell_wyse_3040_immwrt)
            image_count=$(find "$firmware_dir" -maxdepth 1 -type f -size +0c -name '*combined-efi.img.gz' | wc -l)
            ;;
        jdcloud_ipq60xx_immwrt|jdcloud_ipq60xx_ppenss)
            # 该 profile 同时构建 Arthur(re-ss-01) 与 Athena(re-cs-02)。
            arthur_count=$(find "$firmware_dir" -maxdepth 1 -type f -size +0c -name '*jdcloud_re-ss-01*sysupgrade.bin' | wc -l)
            athena_count=$(find "$firmware_dir" -maxdepth 1 -type f -size +0c -name '*jdcloud_re-cs-02*sysupgrade.bin' | wc -l)
            image_count=$((arthur_count + athena_count))
            expected_images=2
            if (( arthur_count < 1 || athena_count < 1 )); then
                log_error "$dev 必须同时包含 Arthur(re-ss-01) 与 Athena(re-cs-02) 的 sysupgrade 镜像"
                return 1
            fi
            ;;
        gehua_ghl-r-001_immwrt|p2w_r619ac-128m_immwrt|sbe1v1k_immwrt)
            image_count=$(find "$firmware_dir" -maxdepth 1 -type f -size +0c -name '*sysupgrade.bin' | wc -l)
            ;;
        *)
            log_error "未定义固件产物校验规则: $dev"
            return 1
            ;;
    esac

    manifest_count=$(find "$firmware_dir" -maxdepth 1 -type f -size +0c -name '*.manifest' | wc -l)
    if (( image_count < expected_images )); then
        log_error "$dev 可刷写镜像数量不足: $image_count/$expected_images"
        return 1
    fi
    if (( manifest_count < 1 )); then
        log_error "$dev 缺少 packages manifest"
        return 1
    fi

    log_success "$dev 固件产物校验通过: $image_count 个可刷写镜像, $manifest_count 个 manifest"
}

is_build_device() {
    [[ "${BUILD_DEVICE:-}" == "$1" ]]
}

group_start() {
    if [[ -n "$GITHUB_ACTIONS" ]]; then
        echo "::group::$1"
    else
        echo -e "${CYAN}==> $1${NC}"
    fi
}

group_end() {
    if [[ -n "$GITHUB_ACTIONS" ]]; then
        echo "::endgroup::"
    fi
}

clone_repo() {
    group_start "正在克隆仓库"
    if [[ ! -d "$BUILD_DIR" ]]; then
        log_info "克隆仓库: $REPO_URL 分支: $REPO_BRANCH"
        if ! git clone --depth 1 -b "$REPO_BRANCH" "$REPO_URL" "$BUILD_DIR"; then
            log_error "错误：克隆仓库 $REPO_URL 失败"
            exit 1
        fi
    fi
    group_end
}

clean_up() {
    group_start "正在清理环境"
    if [[ ! -d "$BUILD_DIR" ]]; then
        log_warn "编译目录 $BUILD_DIR 不存在"
        group_end
        return
    fi
    cd "$BUILD_DIR"
    if [[ -f ".config" ]]; then
        \rm -f ".config"
    fi
    if [[ -d "tmp" ]]; then
        \rm -rf "tmp"
    fi
    if [[ -d "logs" ]]; then
        # 通配符不能写在引号里, 否则不会展开、什么也删不掉; 此处已 cd 到 $BUILD_DIR (失败会因 set -e 退出)
        \rm -rf ./logs/*
    fi
    if [[ -d "feeds" ]]; then
        ./scripts/feeds clean > /dev/null 2>&1
    fi
    mkdir -p "tmp"
    echo "1" >"tmp/.build"
    log_success "环境清理完成"
    group_end
}

reset_feeds_conf() {
    group_start "正在重置仓库状态"
    git reset --hard "origin/$REPO_BRANCH"
    git clean -f -d
    git pull
    if [[ $COMMIT_HASH != "none" ]]; then
        log_info "检出指定提交: $COMMIT_HASH"
        git checkout "$COMMIT_HASH"
    fi
    group_end
}
