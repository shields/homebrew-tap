# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261221.1.tar.gz"
  sha256 "8fcd3a6f1a7e0df4bf4734b2cbc7a3be72e974fb2e7301b96e950b51a33c27f7"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20261221.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "df0d884bea0bc497f39e5e5b93a717b54828432ecaf52d6b5e190f6be969dd72"
    sha256 cellar: :any,                 arm64_linux:   "14f50698a11923362fda159fed5be33f4c900b37e172178b8dd376ca69ed4c65"
    sha256 cellar: :any,                 x86_64_linux:  "ae0eadf1aedd8e0575977e0ae0c513efcdb128477851216961376845cdb3e8e1"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (d941ce3577fd64db189b048e020ad6f07e32010f)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (d941ce3577fd64db189b048e020ad6f07e32010f)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
