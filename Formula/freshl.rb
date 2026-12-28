# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261228.1.tar.gz"
  sha256 "bd589facc398450c8493c2c881e2005ca80bfc0b833f3321c00e40baceddb3c8"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20261228.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "4cc1b314c239684e2178e99026e68b94a87e631a35f615ea30c6eef619d438b6"
    sha256 cellar: :any,                 arm64_linux:   "9a59ec26f539904785f657363cc078a35c68a8b15597b69350b820a0a4a1ae63"
    sha256 cellar: :any,                 x86_64_linux:  "7d1177a27d2fa438c62016a114c7c654ac738f11ff3a224e58be8546868e7374"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (6cf5d43f24b4da404d210827a27fa89765fc8b6e)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (6cf5d43f24b4da404d210827a27fa89765fc8b6e)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
