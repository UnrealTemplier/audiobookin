#!/usr/bin/env bash
set -euo pipefail

url="https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-n9.1-latest-linux64-gpl-9.1.tar.xz"
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
root_dir="$(cd -- "${script_dir}/.." && pwd)"
output_dir="${root_dir}/internal/ffmpeg/bin"
output="${output_dir}/ffmpeg_linux_amd64.gz"

if [[ -f "${output}" && ! -L "${output}" && -s "${output}" ]]; then
    printf 'Файл %s уже существует, загрузка не требуется.\n' "${output}"
    exit 0
fi

mkdir -p -- "${output_dir}"
work_dir="$(mktemp -d)"
temporary_output=""
cleanup() {
    if [[ -n "${temporary_output}" ]]; then
        rm -f -- "${temporary_output}"
    fi
    rm -rf -- "${work_dir}"
}
trap cleanup EXIT

archive="${work_dir}/ffmpeg.tar.xz"
extracted="${work_dir}/extracted"
listing="${work_dir}/listing.txt"
mkdir -p -- "${extracted}"

curl --fail --location --retry 3 --output "${archive}" "${url}"
tar -tf "${archive}" > "${listing}"

member=""
while IFS= read -r entry; do
    case "${entry}" in
        bin/ffmpeg|*/bin/ffmpeg)
            if [[ "${entry}" == /* || "${entry}" == *..* || "${entry}" == -* ]]; then
                printf 'Архив содержит недопустимый путь: %s\n' "${entry}" >&2
                exit 1
            fi
            if [[ -n "${member}" ]]; then
                printf 'Архив содержит несколько бинарников ffmpeg.\n' >&2
                exit 1
            fi
            member="${entry}"
            ;;
    esac
done < "${listing}"

if [[ -z "${member}" ]]; then
    printf 'В архиве не найден бинарник bin/ffmpeg.\n' >&2
    exit 1
fi

tar -xJf "${archive}" -C "${extracted}" --no-same-owner --no-same-permissions -- "${member}"
binary="${extracted}/${member}"
if [[ ! -f "${binary}" || -L "${binary}" ]]; then
    printf 'Извлечённый файл ffmpeg не является обычным бинарником.\n' >&2
    exit 1
fi

temporary_output="$(mktemp "${output_dir}/.ffmpeg_linux_amd64.XXXXXX")"
gzip -9 -n -c "${binary}" > "${temporary_output}"
chmod 0644 "${temporary_output}"
mv -f -- "${temporary_output}" "${output}"
temporary_output=""

printf 'Файл %s создан.\n' "${output}"
