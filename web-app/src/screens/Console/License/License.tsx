// This file is part of MinIO Console Server
// Copyright (c) 2021 MinIO, Inc.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

import React, { Fragment, useEffect } from "react";
import { AGPLV3DarkLogo, Box, PageLayout } from "mds";
import PageHeaderWrapper from "../Common/PageHeaderWrapper/PageHeaderWrapper";
import { setHelpName } from "../../../systemSlice";
import { useAppDispatch } from "../../../store";

// The fork's license notice: the only place the UI shows the license
// (fork note 36).
const links = [
  {
    label: "GNU AGPL v3, full text",
    url: "https://www.gnu.org/licenses/agpl-3.0.html",
  },
  {
    label: "MinIO Console license file",
    url: "https://github.com/aursu/console/blob/master/LICENSE",
  },
  {
    label: "MinIO server license file",
    url: "https://github.com/aursu/minio/blob/master/LICENSE",
  },
  {
    label: "MinIO Console source code",
    url: "https://github.com/aursu/console",
  },
  {
    label: "MinIO server source code",
    url: "https://github.com/aursu/minio",
  },
  {
    label: "Frequently asked questions about the GNU licenses",
    url: "https://www.gnu.org/licenses/gpl-faq.html",
  },
];

const License = () => {
  const dispatch = useAppDispatch();
  useEffect(() => {
    dispatch(setHelpName("license"));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <Fragment>
      <PageHeaderWrapper label="License" />
      <PageLayout>
        <Box
          withBorders
          sx={{
            maxWidth: 800,
            "& .link-text": { color: "#2781B0", fontWeight: 600 },
            "& .min-icon": { width: "188px", height: "62px" },
          }}
        >
          <Box sx={{ marginBottom: 24 }}>
            <AGPLV3DarkLogo />
          </Box>
          <p>
            MinIO Console and the MinIO server of this deployment are free
            software, built from the aursu forks of MinIO. They are licensed
            under the GNU Affero General Public License, version 3 (GNU AGPL
            v3).
          </p>
          <p>
            The license lets you run, study, share and change the software. If
            you run a modified version and let users interact with it over a
            network, you must offer those users its source code (section 13 of
            the license).
          </p>
          <ul>
            {links.map((link) => (
              <li key={link.url}>
                {link.label}:{" "}
                <a
                  className={"link-text"}
                  href={link.url}
                  target={"_blank"}
                  rel={"noopener"}
                >
                  {link.url}
                </a>
              </li>
            ))}
          </ul>
        </Box>
      </PageLayout>
    </Fragment>
  );
};

export default License;
